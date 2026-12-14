package winpipe

import "testing"

func TestNTPathMatches(t *testing.T) {
	const want = `C:\Program Files\Drivetek Connect\DrivetekConnect.exe`
	const dev = `\Device\HarddiskVolume3`
	tests := []struct {
		nt, device, win32 string
		match             bool
	}{
		{`\Device\HarddiskVolume3\Program Files\Drivetek Connect\DrivetekConnect.exe`, dev, want, true},
		{`\device\harddiskvolume3\PROGRAM FILES\drivetek connect\drivetekconnect.EXE`, dev, want, true},
		{`\Device\HarddiskVolume3\Program Files\Drivetek Connect\DrivetekConnect.exe`, dev + `\`, want, true},
		{`\Device\HarddiskVolume4\Program Files\Drivetek Connect\DrivetekConnect.exe`, dev, want, false},
		{`\Device\HarddiskVolume3\Users\me\Program Files\Drivetek Connect\DrivetekConnect.exe`, dev, want, false},
		{`\Device\HarddiskVolume3\Program Files\Drivetek Connect\DrivetekConnect.exe.bak`, dev, want, false},
		{`\Device\HarddiskVolume3\Program Files\Drivetek Connect\DrivetekConnect.exe`, "", want, false},
		{`\Device\HarddiskVolume3\x.exe`, dev, `\\server\share\x.exe`, false},
	}
	for _, tt := range tests {
		if got := ntPathMatches(tt.nt, tt.device, tt.win32); got != tt.match {
			t.Errorf("ntPathMatches(%q, %q, %q) = %v, want %v", tt.nt, tt.device, tt.win32, got, tt.match)
		}
	}
}
