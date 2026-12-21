package main

import (
	"debug/pe"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddWindowsIcon(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	path := filepath.Join(t.TempDir(), "gitkite.exe")
	if err := os.WriteFile(path, emptyWindowsPE(), 0644); err != nil {
		t.Fatal(err)
	}
	if err := addWindowsIcon(path); err != nil {
		t.Fatal(err)
	}
	if err := checkWindowsGUI(path); err != nil {
		t.Fatal(err)
	}
	file, err := pe.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if file.Section(".rsrc") == nil {
		t.Fatal("executable does not include icon resources")
	}
}

func emptyWindowsPE() []byte {
	const peOffset = 0x80
	data := make([]byte, 0x400)
	data[0], data[1] = 'M', 'Z'
	binary.LittleEndian.PutUint32(data[0x3c:], peOffset)
	copy(data[peOffset:], []byte{0x50, 0x45, 0, 0})
	coff := data[peOffset+4:]
	binary.LittleEndian.PutUint16(coff, pe.IMAGE_FILE_MACHINE_AMD64)
	binary.LittleEndian.PutUint16(coff[2:], 1)
	binary.LittleEndian.PutUint16(coff[16:], 240)
	optional := data[peOffset+24:]
	binary.LittleEndian.PutUint16(optional, 0x20b)
	binary.LittleEndian.PutUint32(optional[32:], 0x1000)
	binary.LittleEndian.PutUint32(optional[36:], 0x200)
	binary.LittleEndian.PutUint32(optional[60:], 0x200)
	binary.LittleEndian.PutUint16(optional[68:], pe.IMAGE_SUBSYSTEM_WINDOWS_CUI)
	binary.LittleEndian.PutUint32(optional[108:], 16)
	section := data[peOffset+24+240:]
	copy(section, ".text")
	binary.LittleEndian.PutUint32(section[8:], 0x200)
	binary.LittleEndian.PutUint32(section[12:], 0x1000)
	binary.LittleEndian.PutUint32(section[16:], 0x200)
	binary.LittleEndian.PutUint32(section[20:], 0x200)
	binary.LittleEndian.PutUint32(section[36:], 0x60000020)
	return data
}

func TestBuildEnv(t *testing.T) {
	base := []string{"PATH=/bin", "CGO_ENABLED=1", "CGO_CFLAGS=-O2"}
	for _, goos := range []string{"linux", "windows"} {
		env := buildEnv(goos, base)
		if got := env[len(env)-1]; got != "CGO_ENABLED=0" {
			t.Fatalf("%s: last entry = %q, want CGO_ENABLED=0", goos, got)
		}
	}
	env := strings.Join(buildEnv("darwin", base), "\n")
	for _, want := range []string{
		"\nCGO_ENABLED=1",
		"\nCGO_CFLAGS=-O2 -mmacosx-version-min=" + macOSMinSystem,
		"\nCGO_LDFLAGS=-mmacosx-version-min=" + macOSMinSystem,
	} {
		if !strings.Contains(env, want) {
			t.Fatalf("darwin env lacks %q:\n%s", want, env)
		}
	}
	if len(base) != 3 || base[2] != "CGO_CFLAGS=-O2" {
		t.Fatalf("base environment changed: %q", base)
	}
}

func TestManifestMinSystem(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "viva.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "min_system = \"" + macOSMinSystem + "\""; !strings.Contains(string(data), want) {
		t.Fatalf("viva.toml must declare %s to match the build's deployment target", want)
	}
}

func versionRepo(t *testing.T) func(...string) {
	t.Helper()
	repo := t.TempDir()
	t.Chdir(repo)
	git := func(args ...string) {
		t.Helper()
		base := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "tag.gpgSign=false", "-c", "core.hooksPath=" + repo}
		if out, err := exec.CommandContext(t.Context(), "git", append(base, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-b", "main")
	git("commit", "--allow-empty", "-m", "base")
	return git
}

func TestLocalReleaseVersion(t *testing.T) {
	git := versionRepo(t)
	check := func(want string) {
		t.Helper()
		if strings.HasSuffix(want, "+g") || strings.HasSuffix(want, ".g") {
			id, err := output(t.Context(), "git", "-C", ".", "rev-parse", "--short=10", "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			want += strings.TrimSpace(id)
		}
		if got, err := localReleaseVersion(t.Context()); err != nil || got != want {
			t.Fatalf("local release = %q, %v, want %q", got, err, want)
		}
	}
	check("0.0.0+g")
	git("tag", "v1.2.3-beta.0")
	check("0.0.0+g")
	git("commit", "--allow-empty", "-m", "beta")
	git("tag", "v1.2.3-beta.1")
	check("1.2.3-beta.1")
	git("commit", "--allow-empty", "-m", "after beta")
	check("1.2.3-beta.1+1.g")
	git("tag", "-a", "v1.2.3", "-m", "release")
	check("1.2.3")
}

func TestCIVersion(t *testing.T) {
	t.Setenv("GITHUB_REF_TYPE", "branch")
	t.Setenv("GITHUB_REF_NAME", "v1.2.3")
	t.Setenv("GITHUB_SHA", "abcdef0123456789")
	if version, err := ciVersion(t.Context()); err != nil || version != "git-abcdef0123" {
		t.Fatalf("branch version = %q, %v", version, err)
	}
	t.Setenv("GITHUB_SHA", "short")
	if _, err := ciVersion(t.Context()); err == nil {
		t.Fatal("accepted a truncated SHA")
	}

	git := versionRepo(t)
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	t.Setenv("GITHUB_REF_TYPE", "tag")
	if version, err := ciVersion(t.Context()); err != nil || version != "1.2.3" {
		t.Fatalf("release version = %q, %v", version, err)
	}
	t.Setenv("GITHUB_REF_NAME", "v1.2.4-beta.1")
	if version, err := ciVersion(t.Context()); err != nil || version != "1.2.4-beta.1" {
		t.Fatalf("beta version = %q, %v", version, err)
	}
	t.Setenv("GITHUB_SHA", "abcdef0123456789")
	git("commit", "--allow-empty", "-m", "local only")
	if _, err := ciVersion(t.Context()); err == nil {
		t.Fatal("accepted beta outside origin/main")
	}
	t.Setenv("GITHUB_REF_NAME", "v1.2.3")
	if _, err := ciVersion(t.Context()); err == nil {
		t.Fatal("accepted release outside origin/main")
	}
	for _, tag := range []string{"v1.2.4beta1", "v1.2.4-beta", "v1.2.4-beta.0", "v1.2.4-beta.01"} {
		t.Setenv("GITHUB_REF_NAME", tag)
		if version, err := ciVersion(t.Context()); err != nil || version != "git-abcdef0123" {
			t.Fatalf("non-release tag %s = %q, %v", tag, version, err)
		}
	}
}

func TestChecksumFile(t *testing.T) {
	app := filepath.Join(t.TempDir(), "gitkite")
	if err := os.WriteFile(app, []byte("abc"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := writeChecksum(app); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(app + ".sha256")
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  gitkite\n"
	if err != nil || string(data) != want {
		t.Fatalf("checksum = %q, %v, want %q", data, err, want)
	}
}
