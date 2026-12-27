package cli

import (
	"errors"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func validateRequiredPublicResourceName(label string, name string) error {
	if err := domain.ValidatePublicResourceName(label, name); err != nil {
		if appErr, ok := errors.AsType[*domain.AppError](err); ok {
			return errors.New(appErr.Message)
		}
		return err
	}
	return nil
}
