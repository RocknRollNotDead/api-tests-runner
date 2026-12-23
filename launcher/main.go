// Запускает api-tests-runner через Docker Desktop.
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Архив с проектом вкладывается в exe при сборке.
//
//go:embed project.zip
var project []byte

const url = "http://localhost:8105"

// Свои порт и имена контейнеров, чтобы не мешать обычному запуску из репозитория.
// Порт базы наружу не открываем.
const override = `services:
  database:
    container_name: api-tests-runner-app-db
    ports: !reset []
  test-runner:
    container_name: api-tests-runner-app
    ports: !override
      - "127.0.0.1:8105:8080"
`

func main() {
	err := run()
	if err != nil {
		fmt.Println("\nОшибка:", err)
		wait("Нажмите Enter, чтобы закрыть окно.")
		os.Exit(1)
	}
}

func wait(message string) {
	fmt.Println(message)
	bufio.NewReader(os.Stdin).ReadString('\n')
}

func run() error {
	if err := exec.Command("docker", "info").Run(); err != nil {
		return fmt.Errorf("Docker не отвечает. Установите и запустите Docker Desktop, затем откройте программу снова")
	}

	cache, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		return err
	}
	dir := filepath.Join(cache, "ApiTestsRunner")
	if err := unpack(dir); err != nil {
		return fmt.Errorf("не удалось распаковать проект: %w", err)
	}

	// .dev.env создаётся один раз, ваши правки в нём сохраняются
	env := filepath.Join(dir, ".dev.env")
	if _, err := os.Stat(env); os.IsNotExist(err) {
		example, err := os.ReadFile(filepath.Join(dir, ".example.env"))
		if err != nil {
			return err
		}
		if err := os.WriteFile(env, example, 0o600); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.launcher.yaml"), []byte(override), 0o644); err != nil {
		return err
	}

	fmt.Println("Запускаю контейнеры. Первый раз это занимает несколько минут.")
	if err := compose(dir, "up", "-d", "--build"); err != nil {
		return fmt.Errorf("docker compose завершился с ошибкой: %w", err)
	}

	if err := ready(); err != nil {
		return err
	}
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()

	fmt.Println("\nПриложение открыто:", url)
	fmt.Println("Настройки и REST_API_KEY:", env)
	wait("Нажмите Enter, чтобы остановить приложение.")
	return compose(dir, "stop")
}

func compose(dir string, args ...string) error {
	base := []string{"compose", "-p", "api-tests-runner-app", "-f", "docker-compose.yaml", "-f", "compose.launcher.yaml"}
	cmd := exec.Command("docker", append(base, args...)...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func ready() error {
	client := http.Client{Timeout: 3 * time.Second}
	for i := 0; i < 60; i++ {
		response, err := client.Get(url)
		if err == nil {
			response.Body.Close()
			return nil
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("приложение не ответило на %s, посмотрите: docker logs api-tests-runner-app", url)
}

func unpack(dir string) error {
	archive, err := zip.NewReader(bytes.NewReader(project), int64(len(project)))
	if err != nil {
		return err
	}
	return fs.WalkDir(archive, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		source, err := archive.Open(name)
		if err != nil {
			return err
		}
		defer source.Close()
		data, err := io.ReadAll(source)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
