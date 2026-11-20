package ports

// ImportMaterialSpec requests a published product by exact source designation.
// A cable family requires its documented nominal length to select a SKU.
type ImportMaterialSpec struct {
	Kind     string  `json:"kind"`
	Model    string  `json:"model"`
	LengthMM float64 `json:"length_mm"`
}
