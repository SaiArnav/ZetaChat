package media

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"os/exec"
	"time"

	"github.com/SaiArnav/ZetaChat/internal/quiet"
)

// VideoThumb grabs a small JPEG from a video with ffmpeg. Without ffmpeg it
// returns nil: the video still arrives as a video, just without a preview
// until the phone has downloaded it.
func VideoThumb(path string) []byte { return VideoPoster(path, 100) }

// VideoPoster is the first picture of a video, at most width wide.
func VideoPoster(path string, width int) []byte {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil
	}
	in, err := Inspect(path)
	if err != nil {
		return nil
	}
	// The format is fixed and only files are read: a received "video" could
	// be a playlist that points elsewhere.
	format := "mov"
	switch in.Mime {
	case "video/mp4", "video/quicktime", "video/3gpp":
	case "video/webm", "video/x-matroska":
		format = "matroska"
	case "video/avi":
		format = "avi"
	default:
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := quiet.CommandContext(ctx, bin, "-v", "error", "-protocol_whitelist", "file", "-f", format, "-i", "file:"+path,
		"-frames:v", "1", "-vf", fmt.Sprintf("scale='min(%d,iw)':-2", width), "-f", "mjpeg", "-").Output()
	if err != nil {
		return nil
	}
	return out
}

// videoClip takes frames from a video with ffmpeg: moving stickers are WebM,
// GIFs mostly MP4.
func videoClip(path string, size, most int) (*Clip, error) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, ErrStill
	}
	in, err := Inspect(path)
	if err != nil {
		return nil, err
	}
	if in.Width <= 0 || in.Height <= 0 {
		in.Width, in.Height = size, size
	}
	w, h := Fit(in.Width, in.Height, size)
	w, h = max(2, w), max(2, h)
	format, decoder := "mov", []string(nil)
	if in.Mime == "video/webm" || in.Mime == "video/x-matroska" {
		format, decoder = "matroska", []string{"-c:v", "libvpx-vp9"} // the one that sees what is clear
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	run := func(decoder []string) []byte {
		args := append([]string{"-v", "error", "-protocol_whitelist", "file", "-f", format}, decoder...)
		args = append(args, "-i", "file:"+path, "-an", "-frames:v", fmt.Sprint(most),
			"-vf", fmt.Sprintf("fps=%d,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=black@0", time.Second/clipStep, w, h, w, h),
			"-pix_fmt", "rgba", "-f", "rawvideo", "-")
		out, _ := quiet.CommandContext(ctx, bin, args...).Output()
		return out
	}
	out := run(decoder)
	if len(out) == 0 && decoder != nil {
		out = run(nil)
	}
	c := &Clip{Step: clipStep}
	for n := 4 * w * h; len(out) >= n && len(c.Frames) < most; out = out[n:] {
		im := image.NewNRGBA(image.Rect(0, 0, w, h))
		copy(im.Pix, out[:n])
		to := image.NewRGBA(im.Rect)
		draw.Draw(to, to.Rect, im, image.Point{}, draw.Src)
		c.Frames = append(c.Frames, to)
	}
	if len(c.Frames) < 2 {
		return nil, ErrStill
	}
	return c, nil
}

// CanVideo: is ffmpeg there to take pictures out of a video?
func CanVideo() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}
