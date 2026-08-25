package deployment

import (
	validation "github.com/go-ozzo/ozzo-validation/v4"
	appmodel "github.com/mikhail5545/wasmforge/internal/models/app"
	validationutil "github.com/mikhail5545/wasmforge/internal/util/validation"
)

func (req *GetRequest) Validate() error {
	return validation.ValidateStruct(req,
		validation.Field(&req.ID, validationutil.UUIDRule(true)...),
	)
}

func (req *ListRequest) Validate() error {
	return validation.ValidateStruct(req,
		validation.Field(&req.IDs, validation.Each(validationutil.UUIDRule(true)...)),
		validation.Field(&req.AppIDs, validation.Each(validationutil.UUIDRule(true)...)),
		validation.Field(&req.RouteIDs, validation.Each(validationutil.UUIDRule(true)...)),
		validation.Field(&req.AppVersionIDs, validation.Each(validationutil.UUIDRule(false)...)),
		validation.Field(&req.ExecutionPhases, validation.Each(validation.In(AllExecutionPhases))),
		validation.Field(&req.FailurePolicies, validation.Each(validation.In(AllFailurePolicies))),
		validation.Field(&req.OrderField, validation.Required, validation.In(
			OrderFieldCreatedAt,
			OrderFieldUpdatedAt,
			OrderFieldEnabled,
			OrderFieldExecutionPhase,
			OrderFieldFailurePolicy,
			OrderFieldOrder,
			OrderFieldRevision,
		)),
		validation.Field(&req.OrderDirection, validation.Required, validation.In("asc", "desc", "ASC", "DESC")),
		validation.Field(&req.PageSize, validation.Min(1), validation.Max(100)),
	)
}

func (req *CreateRequest) Validate() error {
	return validation.ValidateStruct(req,
		validation.Field(&req.AppID, validationutil.UUIDRule(true)...),
		validation.Field(&req.RouteID, validationutil.UUIDRule(true)...),
		validation.Field(&req.AppVersionID, validationutil.UUIDRule(false)...),
		validation.Field(&req.AppVersionConstraint, validationutil.SemverConstraintRule(true)...),
		validation.Field(&req.AppType, validation.Required, validation.In(appmodel.TypeApp, appmodel.TypePlugin)),
		validation.Field(&req.FailurePolicy, validation.Required, validation.In(AllFailurePolicies)),
		validation.Field(&req.Order, validation.Required, validation.Min(0),
			validation.When(req.AppType == appmodel.TypeApp, validation.In(0).Error("app deployment order must be zero")),
			validation.When(req.AppType == appmodel.TypePlugin, validation.Min(1).Error("plugin deployment order must be at least one"))),
		validation.Field(&req.ExecutionPhase, validation.Required, validation.In(AllExecutionPhases),
			validation.When(req.AppType == appmodel.TypeApp, validation.In(ExecutionPhaseTerminal).Error("app deployment execution phase must be 'terminal'"))),
		validation.Field(&req.Limits, validation.By(validateExecutionLimits)),
		validation.Field(&req.FailureResponse, validation.By(validateFailureResponse),
			validation.When(req.FailurePolicy == FailurePolicyReturnResponse, validation.Required)),
	)
}

func (d *Deployment) ValidateFor(appType appmodel.Type) error {
	return validation.ValidateStruct(d,
		validation.Field(&d.Order, validation.Required, validation.Min(0),
			validation.When(appType == appmodel.TypeApp, validation.In(0).Error("app deployment order must be zero"))),
		validation.Field(&d.ExecutionPhase, validation.Required, validation.In(AllExecutionPhases),
			validation.When(appType == appmodel.TypeApp, validation.In(ExecutionPhaseTerminal).Error("app deployment execution phase must be 'terminal'"))),
	)
}

func (req *UpdateRequest) Validate() error {
	return validation.ValidateStruct(req,
		validation.Field(&req.ID, validationutil.UUIDRule(true)...),
		validation.Field(&req.AppVersionConstraint, validationutil.SemverConstraintRule(false)...),
		validation.Field(&req.AppType, validation.Required, validation.In(appmodel.TypeApp, appmodel.TypePlugin)),
		validation.Field(&req.FailurePolicy, validation.In(AllFailurePolicies)),
		validation.Field(&req.ExecutionPhase, validation.In(AllExecutionPhases),
			validation.When(req.AppType == appmodel.TypeApp, validation.In(ExecutionPhaseTerminal).Error("app deployment execution phase must be 'terminal'"))),
		validation.Field(&req.Order, validation.Min(0),
			validation.When(req.AppType == appmodel.TypeApp, validation.In(0).Error("app deployment order must be zero")),
			validation.When(req.AppType == appmodel.TypePlugin, validation.Min(1).Error("plugin deployment order must be at least one"))),
		validation.Field(&req.Limits, validation.By(validateExecutionLimits)),
		validation.Field(&req.FailureResponse, validation.By(validateFailureResponse)),
	)
}

func (req *EnableRequest) Validate() error {
	return validation.ValidateStruct(req,
		validation.Field(&req.ID, validationutil.UUIDRule(true)...),
	)
}

func (req *DisableRequest) Validate() error {
	return validation.ValidateStruct(req,
		validation.Field(&req.ID, validationutil.UUIDRule(true)...),
	)
}

func (req *DeleteRequest) Validate() error {
	return validation.ValidateStruct(req,
		validation.Field(&req.ID, validationutil.UUIDRule(true)...),
	)
}

func (req *RollbackRequest) Validate() error {
	return validation.ValidateStruct(req,
		validation.Field(&req.ID, validationutil.UUIDRule(true)...),
		validation.Field(&req.RevisionNumber, validation.Required, validation.Min(1)),
	)
}

func validateExecutionLimits(value any) error {
	var limits ExecutionLimits
	if err := validationutil.ExtractValue(&limits, value); err != nil {
		return err
	}

	return validation.ValidateStruct(&limits,
		validation.Field(&limits.MaxMemoryBytes, validation.Min(65536)),
		validation.Field(&limits.TimeoutMS, validation.Min(0)),
		validation.Field(&limits.Fuel, validation.Min(0)),
		validation.Field(&limits.MaxRequestBodyBytes, validation.Min(0)),
		validation.Field(&limits.MaxResponseBodyBytes, validation.Min(0)),
		validation.Field(&limits.MaxHostCalls, validation.Min(0)),
		validation.Field(&limits.MaxConcurrency, validation.Min(0)),
	)
}

func validateFailureResponse(value any) error {
	var response FailureResponse
	if err := validationutil.ExtractValue(&response, value); err != nil {
		return err
	}

	return validation.ValidateStruct(&response,
		validation.Field(&response.StatusCode, validation.Min(100), validation.Max(599)),
	)
}
