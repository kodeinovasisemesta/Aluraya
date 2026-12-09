// Package api is the cross-module reference validation contract for master data.
package api

import (
	"context"
	"gorm.io/gorm"
)

type Resolver interface {
	ValidateUnit(context.Context, *gorm.DB, string, string) error
	ValidateAction(context.Context, *gorm.DB, string, string) error
}
