//go:build !windows

package main

import "errors"

func showError(string)              {}
func chooseFolder() (string, error) { return "", errors.New("请粘贴项目文件夹的完整路径") }
