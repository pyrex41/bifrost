package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Require a separately supplied digest, even for an offline archive.
func acquireKernel(ctx context.Context, version, sha, archive, out string) (string, error) {
	digest, err := hex.DecodeString(sha)
	if err != nil || len(digest) != sha256.Size {
		return "", fmt.Errorf("require --sha256 with a trusted release digest")
	}
	var src io.ReadCloser
	if archive != "" {
		src, err = os.Open(archive)
	} else {
		url := fmt.Sprintf("https://github.com/Shen-Language/shen-sources/releases/download/shen-%s/ShenOSKernel-%s.tar.gz", version, version)
		req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
		if e != nil {
			return "", e
		}
		resp, e := (&http.Client{Timeout: 3 * time.Minute}).Do(req)
		if e != nil {
			return "", e
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			return "", fmt.Errorf("fetch kernel: %s", resp.Status)
		}
		src = resp.Body
	}
	if err != nil {
		return "", err
	}
	defer src.Close()
	file, err := os.CreateTemp(out, ".archive-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	hash := sha256.New()
	const limit = 128 << 20
	n, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(src, limit+1))
	if err != nil {
		return "", err
	}
	if n > limit || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), sha) {
		return "", fmt.Errorf("oversized archive or kernel SHA-256 mismatch")
	}
	if _, err = file.Seek(0, 0); err != nil {
		return "", err
	}
	gz, err := gzip.NewReader(file)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tmp, err := os.MkdirTemp(out, ".unpack-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err = unpackKernel(gz, tmp, version); err != nil {
		return "", err
	}
	if err = file.Close(); err != nil {
		return "", err
	}
	if err = os.Rename(file.Name(), filepath.Join(out, "release.tar.gz")); err != nil {
		return "", err
	}
	dest := filepath.Join(out, "kernel")
	if err = os.Rename(tmp, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func unpackKernel(src io.Reader, dir, version string) error {
	t := tar.NewReader(src)
	prefix := "ShenOSKernel-" + version + "/"
	left := int64(512 << 20)
	for i := 0; ; i++ {
		h, err := t.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if i >= 20000 || h.Size > left || !strings.HasPrefix(h.Name, prefix) {
			return fmt.Errorf("invalid archive entry %q", h.Name)
		}
		left -= h.Size
		name := strings.TrimSuffix(strings.TrimPrefix(h.Name, prefix), "/")
		if name == "" && h.Typeflag == tar.TypeDir {
			continue
		}
		if !filepath.IsLocal(name) || path.Clean(name) != name || strings.Contains(name, "\\") || strings.Contains("/"+strings.ToLower(name)+"/", "/.git/") {
			return fmt.Errorf("unsafe path %q", name)
		}
		dst := filepath.Join(dir, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err = os.MkdirAll(dst, 0755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err = os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
				return err
			}
			f, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644|os.FileMode(h.Mode)&0111)
			if e != nil {
				return e
			}
			_, e = io.Copy(f, t)
			closeErr := f.Close()
			if e != nil {
				return e
			}
			if closeErr != nil {
				return closeErr
			}
		default:
			return fmt.Errorf("unsupported archive entry %q", name)
		}
	}
	v, err := os.ReadFile(filepath.Join(dir, "VERSION"))
	if err != nil || strings.TrimSpace(string(v)) != version {
		return fmt.Errorf("kernel VERSION mismatch")
	}
	return nil
}
