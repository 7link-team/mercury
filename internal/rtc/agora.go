package rtc

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/AgoraIO/Tools/DynamicKey/AgoraDynamicKey/go/src/rtctokenbuilder2"
)

type Agora struct {
	appID       string
	certificate string
}

func NewAgora(appID, certificate string) (*Agora, error) {
	for _, key := range []string{appID, certificate} {
		if _, err := hex.DecodeString(key); err != nil || len(key) != 32 {
			return nil, errors.New("invalid Agora app ID or certificate")
		}
	}
	return &Agora{appID: appID, certificate: certificate}, nil
}

func (a *Agora) Issue(ctx context.Context, room, participant string, expiresAt time.Time) (Credentials, error) {
	if err := ctx.Err(); err != nil {
		return Credentials{}, err
	}
	lifetime := time.Until(expiresAt) / time.Second
	if lifetime <= 0 || lifetime > 24*60*60 {
		return Credentials{}, errors.New("Agora credential lifetime is outside the supported range")
	}
	token, err := rtctokenbuilder2.BuildTokenWithUserAccount(a.appID, a.certificate, room, participant,
		rtctokenbuilder2.RolePublisher, uint32(lifetime), uint32(lifetime))
	if err != nil {
		return Credentials{}, err
	}
	return Credentials{Token: token, AppID: a.appID}, nil
}

// AgoraForAll serves every tenant with one Agora project, as configured by
// IM_AGORA_APP_ID and IM_AGORA_APP_CERTIFICATE.
func AgoraForAll(appID, certificate string) (*Registry, error) {
	adapter, err := NewAgora(appID, certificate)
	if err != nil {
		return nil, err
	}
	ref := Ref{Provider: "agora", Version: "default"}
	registry, err := NewRegistry(map[Ref]Adapter{ref: adapter}, nil)
	if err != nil {
		return nil, err
	}
	registry.fallback = &ref
	return registry, nil
}

func DecodeConfig(source io.Reader) (*Registry, error) {
	var config struct {
		Agora []struct {
			Version     string `json:"version"`
			AppID       string `json:"app_id"`
			Certificate string `json:"certificate"`
		} `json:"agora"`
		Tenants map[string]Ref `json:"tenants"`
	}
	decoder := json.NewDecoder(source)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return nil, errors.New("invalid RTC configuration JSON")
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("invalid trailing content in RTC configuration")
	}
	providers := make(map[Ref]Adapter, len(config.Agora))
	for _, entry := range config.Agora {
		ref := Ref{Provider: "agora", Version: entry.Version}
		if providers[ref] != nil {
			return nil, errors.New("duplicate Agora provider version")
		}
		adapter, err := NewAgora(entry.AppID, entry.Certificate)
		if err != nil {
			return nil, err
		}
		providers[ref] = adapter
	}
	return NewRegistry(providers, config.Tenants)
}
