package media

import (
	"context"
	"os/exec"
	"time"
)

// VideoThumb grabs a small JPEG from a video with ffmpeg. Without ffmpeg it
// returns nil: the video still arrives as a video, just without a preview
// until the phone has downloaded it.
func VideoThumb(path string) []byte {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "-v", "error", "-i", "file:"+path, "-frames:v", "1",
		"-vf", "scale='min(100,iw)':-2", "-f", "mjpeg", "-").Output()
	if err != nil {
		return nil
	}
	return out
}
