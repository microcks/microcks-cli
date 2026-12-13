/*
 * Copyright The Microcks Authors.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *  http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package connectors

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	cerrdefs "github.com/docker/docker/errdefs"
	"github.com/docker/docker/pkg/jsonmessage"
	"github.com/docker/go-connections/nat"
	"github.com/microcks/microcks-cli/pkg/errors"
	"github.com/moby/term"
)

type ContainerClient interface {
	CreateContainer(opts ContainerOpts) (string, error)
	StartContainer(containerId string) error
	StopContainer(continerId string) error
	ContainerExists(containerId string) (bool, error)
	CloseClient() error
}

type containerClient struct {
	cli *client.Client
}

type ContainerOpts struct {
	Image      string
	Port       string
	AutoRemove bool
	Name       string
	Output     io.Writer
}

const (
	MICROCKS_DEFAULT_PORT = "8080"
	LOCALHOST_IP          = "127.0.0.1"
)

func NewContainerClient(driver string) (ContainerClient, error) {
	switch driver {
	case "docker":
		return NewDockerClient()

	case "podman":
		return NewPodmanClient()

	default:
		return nil, fmt.Errorf("unsupported container driver: %s", driver)
	}
}

var (
	currentGOOS       = runtime.GOOS
	execCommandContext = exec.CommandContext
	defaultSocketPath = "/var/run/docker.sock"
)

// TODO: replace with docker/go-sdk context support
// ConfigureDockerHost ensures DOCKER_HOST points to an active Docker daemon socket.
// On macOS, Docker Desktop may not install the privileged /var/run/docker.sock symlink.
// If DOCKER_HOST is not explicitly set, we look for the user socket or inspect the active context.
func ConfigureDockerHost() error {
	if os.Getenv("DOCKER_HOST") != "" || currentGOOS != "darwin" {
		return nil
	}

	if _, err := os.Stat(defaultSocketPath); err == nil {
		return nil
	}

	// Query the endpoint from the active docker context first to honor user configuration.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	out, err := execCommandContext(ctx, "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}").Output()
	if err == nil {
		if endpoint := strings.TrimSpace(string(out)); strings.HasPrefix(endpoint, "unix://") {
			return os.Setenv("DOCKER_HOST", endpoint)
		}
	}

	// Fall back to the standard Docker Desktop socket path on macOS.
	if homeDir, err := os.UserHomeDir(); err == nil {
		userSocket := filepath.Join(homeDir, ".docker", "run", "docker.sock")
		if _, err := os.Stat(userSocket); err == nil {
			return os.Setenv("DOCKER_HOST", "unix://"+userSocket)
		}
	}

	return nil
}
func NewDockerClient() (*containerClient, error) {
	if err := ConfigureDockerHost(); err != nil {
		return nil, err
	}
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())

	if err != nil {
		return nil, err
	}

	return &containerClient{cli: cli}, nil
}

// PingDockerHost verifies the Docker-API endpoint at DOCKER_HOST actually
// answers. The raw client honors DOCKER_HOST with no fallback, so this catches
// an unreachable endpoint (e.g. a stopped Podman machine) before testcontainers-go
// silently resolves to a different runtime.
func PingDockerHost() error {
	if err := ConfigureDockerHost(); err != nil {
		return err
	}
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return err
	}
	defer cli.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = cli.Ping(ctx)
	return err
}

func ConfigurePodmanHost() error {
	switch runtime.GOOS {
	case "windows":
		out, err := exec.Command("podman", "machine", "inspect", "--format", "{{.ConnectionInfo.PodmanPipe.Path}}").Output()
		if err != nil {
			return fmt.Errorf("resolving podman pipe path (is the podman machine running?): %w", err)
		}
		socketPath := strings.TrimSpace(string(out))
		return os.Setenv("DOCKER_HOST", "npipe:////"+strings.TrimPrefix(socketPath, "\\\\"))
	case "darwin":
		out, err := exec.Command("podman", "machine", "inspect", "--format", "{{.ConnectionInfo.PodmanSocket.Path}}").Output()
		if err != nil {
			return fmt.Errorf("resolving podman socket path (is the podman machine running?): %w", err)
		}
		return os.Setenv("DOCKER_HOST", "unix://"+strings.TrimSpace(string(out)))
	case "linux":
		out, err := exec.Command("podman", "info", "--format", "{{.Host.RemoteSocket.Path}}").Output()
		if err != nil {
			return fmt.Errorf("resolving podman socket path: %w", err)
		}
		return os.Setenv("DOCKER_HOST", "unix://"+strings.TrimSpace(string(out)))
	}
	return nil
}

func NewPodmanClient() (*containerClient, error) {
	if err := ConfigurePodmanHost(); err != nil {
		return nil, err
	}

	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())

	if err != nil {
		return nil, err
	}

	return &containerClient{cli: cli}, nil
}

func (cli *containerClient) CreateContainer(opts ContainerOpts) (containerID string, resultErr error) {
	ctx := context.Background()

	if opts.Name != "" {
		exists, err := cli.ContainerExists(opts.Name)
		if err != nil {
			return "", errors.Wrap(errors.KindEnvironment, fmt.Errorf("checking existing container %q: %w", opts.Name, err))
		}
		if exists {
			return "", errors.Wrapf(errors.KindEnvironment, "a container named %q already exists", opts.Name)
		}
	}

	// Define exposed port and bindings
	exposedPort, err := nat.NewPort("tcp", "8080")
	if err != nil {
		return "", errors.Wrap(errors.KindEnvironment, fmt.Errorf("creating exposed container port: %w", err))
	}
	portBindings := nat.PortMap{
		exposedPort: []nat.PortBinding{
			{
				HostIP:   LOCALHOST_IP,
				HostPort: opts.Port,
			},
		},
	}

	out, err := cli.cli.ImagePull(ctx, opts.Image, image.PullOptions{})
	if err != nil {
		return "", err
	}
	defer func() {
		if err := out.Close(); err != nil {
			if resultErr == nil {
				resultErr = fmt.Errorf("closing image pull stream: %w", err)
			} else {
				resultErr = fmt.Errorf("%v; closing image pull stream: %w", resultErr, err)
			}
		}
	}()

	progress := opts.Output
	if progress == nil {
		progress = os.Stdout
	}
	var fd uintptr
	var isTerminal bool
	if outputFile, ok := progress.(*os.File); ok {
		fd, isTerminal = term.GetFdInfo(outputFile)
	}

	err = jsonmessage.DisplayJSONMessagesStream(
		out,
		progress,
		fd,
		isTerminal,
		nil,
	)
	if err != nil {
		return "", err
	}
	resp, err := cli.cli.ContainerCreate(
		ctx,
		&container.Config{
			Image:        opts.Image,
			ExposedPorts: nat.PortSet{exposedPort: struct{}{}},
		},
		&container.HostConfig{
			PortBindings: portBindings,
			AutoRemove:   opts.AutoRemove,
		}, nil, nil, opts.Name)

	if err != nil {
		return "", err
	}

	return resp.ID, nil
}

func (cli *containerClient) StartContainer(containerId string) error {
	ctx := context.Background()
	return cli.cli.ContainerStart(ctx, containerId, container.StartOptions{})
}

func (cli *containerClient) StopContainer(containerId string) error {
	ctx := context.Background()

	fmt.Print("Stopping container ", containerId, "... ")
	noWaitTimeout := 0 // to not wait for the container to exit gracefully
	return cli.cli.ContainerStop(ctx, containerId, container.StopOptions{Timeout: &noWaitTimeout})
}

// ContainerExists reports whether the container is still known to the
// runtime. "No such container" is a regular outcome here, not an error,
// so callers can reconcile stale config entries.
func (cli *containerClient) ContainerExists(containerId string) (bool, error) {
	ctx := context.Background()
	_, err := cli.cli.ContainerInspect(ctx, containerId)
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (cli *containerClient) CloseClient() error {
	return cli.cli.Close()
}
