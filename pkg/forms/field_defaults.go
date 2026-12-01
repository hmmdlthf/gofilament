package forms

import "context"

// Typed Default / DefaultUsing for every field, so they chain like the
// field's other setters (BaseField's return *BaseField). DefaultUsing
// computes a new record's default per request (see BaseField.DefaultUsing);
// it wins over Default.

// DefaultUsing computes the field's default per request.
func (f *SelectField) DefaultUsing(fn func(ctx context.Context) any) *SelectField {
	f.BaseField.DefaultUsing(fn)
	return f
}

// DefaultUsing computes the field's default per request.
func (f *ToggleField) DefaultUsing(fn func(ctx context.Context) any) *ToggleField {
	f.BaseField.DefaultUsing(fn)
	return f
}

// DefaultUsing computes the field's default per request.
func (f *DatePickerField) DefaultUsing(fn func(ctx context.Context) any) *DatePickerField {
	f.BaseField.DefaultUsing(fn)
	return f
}

// Default sets the field's value on new records.
func (f *DatePickerField) Default(val any) *DatePickerField {
	f.BaseField.Default(val)
	return f
}

// DefaultUsing computes the field's default per request.
func (f *TextareaField) DefaultUsing(fn func(ctx context.Context) any) *TextareaField {
	f.BaseField.DefaultUsing(fn)
	return f
}

// Default sets the field's value on new records.
func (f *TextareaField) Default(val any) *TextareaField {
	f.BaseField.Default(val)
	return f
}

// DefaultUsing computes the field's default per request.
func (f *RadioField) DefaultUsing(fn func(ctx context.Context) any) *RadioField {
	f.BaseField.DefaultUsing(fn)
	return f
}

// DefaultUsing computes the field's default per request.
func (f *HiddenField) DefaultUsing(fn func(ctx context.Context) any) *HiddenField {
	f.BaseField.DefaultUsing(fn)
	return f
}

// DefaultUsing computes the field's default per request.
func (f *TimePickerField) DefaultUsing(fn func(ctx context.Context) any) *TimePickerField {
	f.BaseField.DefaultUsing(fn)
	return f
}

// Default sets the field's value on new records.
func (f *TimePickerField) Default(val any) *TimePickerField {
	f.BaseField.Default(val)
	return f
}

// DefaultUsing computes the field's default per request.
func (f *ColorPickerField) DefaultUsing(fn func(ctx context.Context) any) *ColorPickerField {
	f.BaseField.DefaultUsing(fn)
	return f
}

// Default sets the field's value on new records.
func (f *ColorPickerField) Default(val any) *ColorPickerField {
	f.BaseField.Default(val)
	return f
}

// DefaultUsing computes the field's default per request.
func (f *TagsInputField) DefaultUsing(fn func(ctx context.Context) any) *TagsInputField {
	f.BaseField.DefaultUsing(fn)
	return f
}

// Default sets the field's value on new records.
func (f *TagsInputField) Default(val any) *TagsInputField {
	f.BaseField.Default(val)
	return f
}

// DefaultUsing computes the field's default per request.
func (f *CheckboxListField) DefaultUsing(fn func(ctx context.Context) any) *CheckboxListField {
	f.BaseField.DefaultUsing(fn)
	return f
}

// Default sets the field's value on new records.
func (f *CheckboxListField) Default(val any) *CheckboxListField {
	f.BaseField.Default(val)
	return f
}

// DefaultUsing computes the field's default per request.
func (f *CustomField) DefaultUsing(fn func(ctx context.Context) any) *CustomField {
	f.BaseField.DefaultUsing(fn)
	return f
}
