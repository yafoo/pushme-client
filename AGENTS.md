# 项目约定

## Windows 本地测试包

- 用户在本机直接运行可执行文件测试，不需要 zip 或其他压缩包。
- 生成测试包前，先检查 `dist\windows-amd64\PushMe.exe` 是否正在运行；如果正在运行，先退出或结束该进程，等待文件锁释放。
- 在仓库根目录运行以下命令，直接构建到 `dist\windows-amd64\PushMe.exe`：

  ```powershell
  go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 build -platform windows/amd64 -skip-installer
  ```

- 不要生成 zip，也不要为了绕过占用而改输出到其他目录。
