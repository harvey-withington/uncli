package app

import (
	"context"
	"fmt"

	"github.com/harvey-withington/uncli/app/internal/notify"
)

// What a paired device does with this PC's containers, this PC says
// (decisions 0033, 0055), so none changes, goes or stops here unseen.

// ContainerLabel is a container by name, or its id if it has none.
func (s *Service) ContainerLabel(id string) string {
	if p, ok := s.profile(id); ok && p.Label != "" {
		return p.Label
	}
	return id
}

// containerNote says what a device did to a container; did takes its name.
func (s *Service) containerNote(id, title, device, did, label string) {
	s.showNote(notify.Note{Key: "container-" + id, Title: title,
		Body: fmt.Sprintf("%s %s the container %q here. See Settings → Containers.", device, did, label)})
}

// SaveContainerFrom is SaveContainer from a paired device.
func (s *Service) SaveContainerFrom(p ContainerProfile, device string) error {
	did := "added"
	if _, ok := s.profile(p.ID); ok {
		did = "changed"
	}
	if err := s.SaveContainer(p); err != nil {
		return err
	}
	s.containerNote(p.ID, "Container "+did, device, did, s.ContainerLabel(p.ID))
	return nil
}

// RemoveContainerFrom is RemoveContainer from a paired device.
func (s *Service) RemoveContainerFrom(ctx context.Context, id, device string) error {
	if err := s.RemoveContainer(ctx, id); err != nil {
		return err
	}
	s.containerNote(id, "Container removed", device, "removed", s.ContainerLabel(id))
	return nil
}

// RemoveContainerConfigFrom is RemoveContainerConfig from a paired device:
// a built-in container is reset, one of the user's own deleted.
func (s *Service) RemoveContainerConfigFrom(ctx context.Context, id, device string) error {
	label := s.ContainerLabel(id) // gone once it's deleted
	if err := s.RemoveContainerConfig(ctx, id); err != nil {
		return err
	}
	did := "deleted"
	if _, ok := s.profile(id); ok {
		did, label = "reset", s.ContainerLabel(id)
	}
	s.containerNote(id, "Container "+did, device, did, label)
	return nil
}

// StopContainersFrom is StopContainers from a paired device.
func (s *Service) StopContainersFrom(ctx context.Context, device string) error {
	if err := s.StopContainers(ctx); err != nil {
		return err
	}
	s.showNote(notify.Note{Key: "containers-stopped", Title: "Containers stopped",
		Body: fmt.Sprintf("%s stopped UNCLI's containers here.", device)})
	return nil
}
