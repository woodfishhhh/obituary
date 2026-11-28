package lifecycle

import (
	"encoding/json"
	"fmt"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/docker"
)

func (s *Service) purgeDockerVolume(result *GraveResult, dryRun bool) error {
	b := result.Burial
	if b == nil || b.VolumeArchiveDigest == "" {
		result.Error = "Docker volume archive has no verification digest"
		return nil
	}
	if b.PurgeIntent == nil && s.requireElapsedRetention(b.Kind) && b.PurgeAt.After(s.now()) {
		result.Error = fmt.Sprintf("#%d: volume retention has not elapsed", b.ID)
		return nil
	}
	if prov, ok := s.provider(b.Kind); ok && !usesLocalGraveArchive(b.Kind, prov) {
		return s.purgeCustomVolumeProvider(result, prov, dryRun)
	}
	return s.purgeRootedDockerVolume(result, dryRun)
}

func (s *Service) purgeCustomVolumeProvider(result *GraveResult, prov extres.Provider, dryRun bool) error {
	b := result.Burial
	if b.Volume == nil {
		result.Error = "grave has no Docker volume identity"
		return nil
	}
	cred := docker.EncodeVolumeCredential(*b.Volume)
	if err := prov.Validate(cred); err != nil {
		result.Error = err.Error()
		return nil
	}
	if dryRun {
		result.Action = ActionPurged
		return nil
	}
	if err := s.beginPurge(b, "volume retention elapsed"); err != nil {
		return err
	}
	if err := prov.Purge(s.Store.Context(), cred, burialVolumeArtifact(*b), extres.MutateHooks{}); err != nil {
		result.Error = err.Error()
		return nil
	}
	result.Action = ActionPurged
	return s.commitPurge(*result)
}

func (s *Service) purgeRootedDockerVolume(result *GraveResult, dryRun bool) error {
	b := result.Burial
	if err := s.validateBurialVolume(*b); err != nil {
		result.Error = err.Error()
		return nil
	}
	h, err := s.openVolumeArchive(*b, b.PurgeIntent != nil)
	if err != nil {
		result.Error = err.Error()
		return nil
	}
	defer h.Close()
	if err := verifyVolumePurgeArchive(h, *b); err != nil {
		result.Error = err.Error()
		return nil
	}
	if dryRun {
		result.Action = ActionPurged
		return nil
	}
	if err := s.beginPurge(b, "volume retention elapsed"); err != nil {
		return err
	}
	if err := s.removeRootedVolumeArchive(h, *b); err != nil {
		result.Error = err.Error()
		return nil
	}
	result.Action = ActionPurged
	return s.commitPurge(*result)
}

func (s *Service) validateBurialVolume(b Burial) error {
	if b.Volume == nil {
		return nil
	}
	if err := b.Volume.Check(); err != nil {
		return err
	}
	if prov, ok := s.provider(b.Kind); ok {
		return prov.Validate(docker.EncodeVolumeCredential(*b.Volume))
	}
	return nil
}

func (s *Service) removeRootedVolumeArchive(h *volumeArchiveHandle, b Burial) error {
	if prov, ok := s.provider(b.Kind); ok && b.Volume != nil {
		hooks := extres.MutateHooks{
			BeforeSend: func(string, json.RawMessage) error { return removeVolumeArchive(h) },
		}
		return prov.Purge(s.Store.Context(), docker.EncodeVolumeCredential(*b.Volume), burialVolumeArtifact(b), hooks)
	}
	return removeVolumeArchive(h)
}
