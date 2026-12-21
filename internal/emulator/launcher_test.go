package emulator

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestLaunchArgs(t *testing.T) {
	extra := []string{"-no-boot-anim", "-gpu", "swiftshader"}
	cases := []struct {
		name    string
		variant Variant
		want    []string
	}{
		{
			name:    "boot",
			variant: VariantBoot,
			want:    []string{"@Pixel_4", "-no-boot-anim", "-gpu", "swiftshader"},
		},
		{
			name:    "cold boot",
			variant: VariantColdBoot,
			want:    []string{"@Pixel_4", "-no-snapshot", "-no-boot-anim", "-gpu", "swiftshader"},
		},
		{
			name:    "no audio",
			variant: VariantNoAudio,
			want:    []string{"@Pixel_4", "-no-audio", "-no-boot-anim", "-gpu", "swiftshader"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := LaunchArgs("Pixel_4", tc.variant, extra)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("LaunchArgs = %v, want %v", got, tc.want)
			}
		})
	}

	got := LaunchArgs("Pixel_4", VariantColdBoot, extra)
	got[2] = "mutated"
	if extra[0] != "-no-boot-anim" {
		t.Fatalf("LaunchArgs mutated extra flags: %v", extra)
	}
}

func TestLaunchMissingBinary(t *testing.T) {
	err := Launch("/definitely/not/emulator", "Pixel_4", VariantBoot, nil)
	if err == nil {
		t.Fatal("expected missing emulator error")
	}
	if err.Error() != "emulator binary not found at /definitely/not/emulator" {
		t.Fatalf("error = %q", err)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing error should match fs.ErrNotExist: %v", err)
	}
}

func TestLaunchWaitsForExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as the emulator")
	}
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	script := filepath.Join(dir, "emulator")
	body := "#!/bin/sh\necho \"$@\" > " + argsFile + "\nexit 3\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}

	err := Launch(script, "Pixel_4", VariantColdBoot, []string{"-no-boot-anim"})
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("Launch() error = %v, want exit status 3", err)
	}
	got, readErr := os.ReadFile(argsFile)
	if readErr != nil {
		t.Fatalf("emulator did not run before Launch returned: %v", readErr)
	}
	if string(got) != "@Pixel_4 -no-snapshot -no-boot-anim\n" {
		t.Fatalf("emulator args = %q", got)
	}
}
