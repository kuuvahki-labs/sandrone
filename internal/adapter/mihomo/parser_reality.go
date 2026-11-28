package mihomo

import (
	"github.com/kuuvahki-labs/sandrone/internal/adapter/shared"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func validateMihomoRealityPQ(proxy map[string]any) error {
	xhttp := shared.AnyMapValue(proxy["xhttp-opts"])
	download := shared.AnyMapValue(xhttp["download-settings"])
	for _, source := range []struct {
		path    string
		options map[string]any
	}{
		{path: "reality-opts", options: shared.AnyMapValue(proxy["reality-opts"])},
		{path: "xhttp-opts.download-settings.reality-opts", options: shared.AnyMapValue(download["reality-opts"])},
	} {
		if _, valid := mihomoRealityPQ(source.options); !valid {
			return domain.NewError(domain.CodeParseFailed, "mihomo "+source.path+".support-x25519mlkem768 must be a boolean or integer")
		}
	}
	return nil
}

func mihomoRealityPQ(options map[string]any) (*bool, bool) {
	value, present := options["support-x25519mlkem768"]
	if !present {
		return nil, true
	}
	var support bool
	switch value := value.(type) {
	case bool:
		support = value
	case int:
		support = value != 0
	case int64:
		support = value != 0
	case uint64:
		support = value != 0
	default:
		return nil, false
	}
	return &support, true
}
