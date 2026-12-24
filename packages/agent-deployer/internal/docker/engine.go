package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// engine speaks the Docker Engine API over plain HTTP: the deployer reaches it only through docker-socket-proxy,
// which opens the container and image endpoints and nothing else.
type engine struct {
	baseURL *url.URL
	client  *http.Client
}

var errNotFound = errors.New("not found")

type containerState struct {
	Running bool
	// Docker reports a container it is about to restart as running.
	Restarting bool
	Health     *struct{ Status string }
}

type containerConfig struct {
	// The name the container was created from; the Image beside Config is an ID.
	Image  string
	Labels map[string]string
}

type containerInspect struct {
	State        containerState
	RestartCount int
	Config       containerConfig
	Mounts       []containerMount
}

type containerMount struct {
	Type        string
	Name        string
	Destination string
	RW          bool
}

func (c *containerInspect) isUp() bool { return c.State.Running && !c.State.Restarting }

func (e *engine) inspectContainer(ctx context.Context, name string) (*containerInspect, error) {
	var inspect containerInspect
	if err := e.call(ctx, http.MethodGet, "/containers/"+url.PathEscape(name)+"/json", nil, &inspect); err != nil {
		return nil, err
	}
	return &inspect, nil
}

func (e *engine) createContainer(ctx context.Context, name string, spec any) (string, error) {
	var created struct{ Id string }
	if err := e.call(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(name), spec, &created); err != nil {
		return "", err
	}
	return created.Id, nil
}

func (e *engine) startContainer(ctx context.Context, id string) error {
	return e.call(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/start", nil, nil)
}

// The container is killed at once, as a forced removal does: an agent keeps nothing on its read-only root.
func (e *engine) stopContainer(ctx context.Context, name string) error {
	err := e.call(ctx, http.MethodPost, "/containers/"+url.PathEscape(name)+"/stop?t=0", nil, nil)
	if errors.Is(err, errNotFound) {
		return nil
	}
	return err
}

func (e *engine) renameContainer(ctx context.Context, name, newName string) error {
	return e.call(ctx, http.MethodPost, "/containers/"+url.PathEscape(name)+"/rename?name="+url.QueryEscape(newName), nil, nil)
}

func (e *engine) removeContainer(ctx context.Context, name string) error {
	err := e.call(ctx, http.MethodDelete, "/containers/"+url.PathEscape(name)+"?force=true", nil, nil)
	if errors.Is(err, errNotFound) {
		return nil
	}
	return err
}

// Unlike docker run, the Engine API does not pull a missing image on create. Pulling only a missing one keeps a
// development image, which exists only locally, and a pinned tag never changes once pulled.
func (e *engine) ensureImage(ctx context.Context, image string) error {
	err := e.call(ctx, http.MethodGet, "/images/"+image+"/json", nil, nil)
	if err == nil || !errors.Is(err, errNotFound) {
		return err
	}
	body, err := e.send(ctx, http.MethodPost, "/images/create?fromImage="+url.QueryEscape(image), nil)
	if err != nil {
		return err
	}
	defer body.Close()
	// The pull answers 200 and reports its failure in the progress stream.
	scanner := bufio.NewScanner(body)
	for scanner.Scan() {
		var event struct{ Error string }
		if json.Unmarshal(scanner.Bytes(), &event) == nil && event.Error != "" {
			return fmt.Errorf("pull %s: %s", image, event.Error)
		}
	}
	return scanner.Err()
}

func (e *engine) call(ctx context.Context, method, path string, in, out any) error {
	body, err := e.send(ctx, method, path, in)
	if err != nil {
		return err
	}
	defer body.Close()
	if out == nil {
		_, err = io.Copy(io.Discard, body)
		return err
	}
	if err := json.NewDecoder(body).Decode(out); err != nil {
		return fmt.Errorf("docker %s %s: decode answer: %w", method, path, err)
	}
	return nil
}

func (e *engine) send(ctx context.Context, method, path string, in any) (io.ReadCloser, error) {
	var payload io.Reader
	if in != nil {
		encoded, err := json.Marshal(in)
		if err != nil {
			return nil, fmt.Errorf("docker %s %s: encode request: %w", method, path, err)
		}
		payload = bytes.NewReader(encoded)
	}
	target, err := e.baseURL.Parse(strings.TrimPrefix(path, "/"))
	if err != nil {
		return nil, fmt.Errorf("docker %s %s: %w", method, path, err)
	}
	request, err := http.NewRequestWithContext(ctx, method, target.String(), payload)
	if err != nil {
		return nil, fmt.Errorf("docker %s %s: %w", method, path, err)
	}
	if in != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := e.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("docker engine unreachable: %w", err)
	}
	if response.StatusCode == http.StatusNotFound {
		response.Body.Close()
		return nil, fmt.Errorf("docker %s %s: %w", method, path, errNotFound)
	}
	// Docker answers 304 when the container is already started or stopped, as asked.
	if response.StatusCode >= 300 && response.StatusCode != http.StatusNotModified {
		defer response.Body.Close()
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("docker %s %s: HTTP %d %s", method, path, response.StatusCode, strings.TrimSpace(string(detail)))
	}
	return response.Body, nil
}
