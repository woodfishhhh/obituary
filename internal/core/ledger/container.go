package ledger

import (
	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/docker"
)

const (
	KindContainer    = "container"
	KindDockerVolume = "docker-volume"
)

func validateContainerState(st State) error {
	for _, it := range st.Items {
		if err := validateObjectKind(it.Kind, it.Container, it.Volume, it.External, it.Identity); err != nil {
			return err
		}
	}
	for _, b := range st.Burials {
		if err := validateObjectKind(b.Kind, b.Container, b.Volume, b.External, b.Identity); err != nil {
			return err
		}
	}
	for _, p := range st.Proposals {
		for _, c := range p.Candidates {
			if err := validateObjectKind(c.Kind, c.Container, c.Volume, c.External, nil); err != nil {
				return err
			}
		}
	}
	if err := validateContainerIntents(st); err != nil {
		return err
	}
	return validateExternalIntents(st)
}

func validateObjectKind(kind string, container *docker.Identity, volume *docker.Volume, external *extres.Credential, file *Identity) error {
	if kind == "" && container == nil && volume == nil && external == nil {
		return nil
	}
	if kind == KindContainer && container != nil && container.Valid() && volume == nil && external == nil && file == nil {
		return nil
	}
	if kind == KindDockerVolume && volume != nil && volume.Check() == nil && container == nil && external == nil && file == nil {
		return nil
	}
	if external != nil && ValidExternalCredential(kind, *external) && container == nil && volume == nil && file == nil {
		return nil
	}
	return docker.ErrIdentity
}

func ContainerIdentity(kind string, id *docker.Identity) error {
	if kind != KindContainer || id == nil || !id.Valid() {
		return docker.ErrIdentity
	}
	return nil
}
