package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ngq/admin-platform/internal/pkg/prdimage"
)

func collectImages(dir string, body []byte) (string, map[string][]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", nil, err
	}
	defer root.Close()
	images := make(map[string][]byte)
	paths := make(map[string]string)
	total := 0
	text, err := prdimage.Rewrite(body, func(rel string) (string, error) {
		if name, ok := paths[rel]; ok {
			return name, nil
		}
		if len(paths) >= prdimage.MaxFiles {
			return "", fmt.Errorf("单次最多同步 500 张图片")
		}
		filename := filepath.FromSlash(rel)
		info, err := root.Stat(filename)
		if err != nil {
			return "", fmt.Errorf("读取图片 %q：%w", rel, err)
		}
		if !info.Mode().IsRegular() || info.Size() > prdimage.MaxFile {
			return "", fmt.Errorf("%q 不是普通文件或超过 25 MiB", rel)
		}
		f, err := root.Open(filename)
		if err != nil {
			return "", err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, prdimage.MaxFile+1))
		if err != nil {
			return "", err
		}
		name, err := prdimage.Name(data)
		if err != nil {
			return "", fmt.Errorf("%q：%w", rel, err)
		}
		if _, exists := images[name]; !exists {
			total += len(data)
			if total > prdimage.MaxTotal {
				return "", fmt.Errorf("本地图片合计超过 50 MiB")
			}
			images[name] = data
		}
		paths[rel] = name
		return name, nil
	})
	return text, images, err
}
