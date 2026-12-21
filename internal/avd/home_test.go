package avd

import (
	"path/filepath"
	"testing"
)

func TestResolveHome(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	avdHome := filepath.Join(base, "custom-avd")
	prefsRoot := filepath.Join(base, "prefs")
	sdkHome := filepath.Join(base, "sdk-home")

	lookup := func(values map[string]string) func(string) string {
		return func(key string) string {
			return values[key]
		}
	}

	tests := []struct {
		name string
		env  map[string]string
		home string
		want string
	}{
		{
			name: "avd home wins",
			env: map[string]string{
				"ANDROID_AVD_HOME":   avdHome,
				"ANDROID_PREFS_ROOT": prefsRoot,
				"ANDROID_SDK_HOME":   sdkHome,
			},
			home: home,
			want: avdHome,
		},
		{
			name: "unknown user home",
			env:  map[string]string{},
			home: "",
			want: "",
		},
		{
			name: "variable without a user home",
			env:  map[string]string{"ANDROID_AVD_HOME": avdHome},
			home: "",
			want: avdHome,
		},
		{
			name: "prefs root beats sdk home",
			env: map[string]string{
				"ANDROID_PREFS_ROOT": prefsRoot,
				"ANDROID_SDK_HOME":   sdkHome,
			},
			home: home,
			want: filepath.Join(prefsRoot, "avd"),
		},
		{
			name: "sdk home",
			env: map[string]string{
				"ANDROID_SDK_HOME": sdkHome,
			},
			home: home,
			want: filepath.Join(sdkHome, "avd"),
		},
		{
			name: "default",
			env:  map[string]string{},
			home: home,
			want: filepath.Join(home, ".android", "avd"),
		},
		{
			name: "relative values ignored",
			env: map[string]string{
				"ANDROID_AVD_HOME":   filepath.Join("relative", "avd"),
				"ANDROID_PREFS_ROOT": "relative-prefs",
				"ANDROID_SDK_HOME":   "relative-sdk",
			},
			home: home,
			want: filepath.Join(home, ".android", "avd"),
		},
		{
			name: "empty values ignored",
			env: map[string]string{
				"ANDROID_AVD_HOME": "",
				"ANDROID_SDK_HOME": sdkHome,
			},
			home: home,
			want: filepath.Join(sdkHome, "avd"),
		},
		{
			name: "unrelated variables ignored",
			env: map[string]string{
				"ANDROID_EMULATOR_HOME": filepath.Join(base, "emulator"),
				"ANDROID_USER_HOME":     filepath.Join(base, "user"),
			},
			home: home,
			want: filepath.Join(home, ".android", "avd"),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ResolveHome(lookup(test.env), test.home)
			if got != test.want {
				t.Fatalf("ResolveHome() = %q, want %q", got, test.want)
			}
		})
	}
}
