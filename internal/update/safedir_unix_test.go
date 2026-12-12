//go:build unix

package update

import (
	"os"
	"testing"
)

func TestCheckSafeExeDir_Modes(t *testing.T) {
	tests := []struct {
		name    string
		mode    os.FileMode
		wantErr bool
	}{
		{"0755", 0o755, false},
		{"0775 own private group", 0o775, false},
		{"0777 world-writable", 0o777, true},
		{"0757 world-writable only", 0o757, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Chmod(dir, tc.mode); err != nil {
				t.Fatal(err)
			}
			if tc.mode&0o020 != 0 && !isOwnPrivateGroup(uint32(os.Getgid())) {
				t.Skip("primary group is not a user-private group on this host")
			}
			err := checkSafeExeDir(dir)
			if (err != nil) != tc.wantErr {
				t.Errorf("checkSafeExeDir(%v) error = %v, wantErr %v", tc.mode, err, tc.wantErr)
			}
		})
	}
}
