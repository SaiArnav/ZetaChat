package media

import (
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestVideoPoster(t *testing.T) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	for _, name := range []string{"a.mp4", "a.webm"} {
		p := filepath.Join(dir, name)
		if out, err := exec.Command(bin, "-v", "error", "-f", "lavfi", "-i", "testsrc=s=320x240:d=1:r=5", p).CombinedOutput(); err != nil {
			t.Logf("%s: %s", name, out)
			continue
		}
		b := VideoPoster(p, 200)
		q := filepath.Join(dir, name+".jpg")
		_ = os.WriteFile(q, b, 0o600)
		f, _ := os.Open(q)
		im, err := jpeg.Decode(f)
		f.Close()
		if err != nil || im.Bounds().Dx() != 200 {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// A playlist that calls itself a video must not be followed.
	p := filepath.Join(dir, "list.mp4")
	_ = os.WriteFile(p, []byte("#EXTM3U\n#EXTINF:1,\nfile:"+filepath.Join(dir, "a.mp4")+"\n"), 0o600)
	if VideoPoster(p, 200) != nil {
		t.Fatal("a playlist was followed")
	}
}
