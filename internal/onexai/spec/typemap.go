package spec

// MapOpenAPIType maps an OpenAPI (JSON Schema) scalar `type` + `format` pair to
// the canonical FieldType triple (Go / Protobuf / GORM).
//
// Arrays, objects and free-form schemas are handled structurally by the parser
// (which sets IsArray/IsMap/Kind) and are not expected here; callers still get a
// safe default for an unrecognized type.
func MapOpenAPIType(typ, format string) FieldType {
	switch typ {
	case "string":
		switch format {
		case "date-time":
			return FieldType{Go: "time.Time", Proto: "google.protobuf.Timestamp", GORM: "datetime"}
		case "date":
			return FieldType{Go: "string", Proto: "string", GORM: "date"}
		case "byte", "binary":
			return FieldType{Go: "[]byte", Proto: "bytes", GORM: "blob"}
		case "uuid":
			return FieldType{Go: "string", Proto: "string", GORM: "char(36)"}
		case "email", "password", "hostname", "ipv4", "ipv6":
			return FieldType{Go: "string", Proto: "string", GORM: "varchar(255)"}
		default:
			return FieldType{Go: "string", Proto: "string", GORM: "text"}
		}
	case "integer":
		switch format {
		case "int32":
			return FieldType{Go: "int32", Proto: "int32", GORM: "int"}
		case "int64":
			return FieldType{Go: "int64", Proto: "int64", GORM: "bigint"}
		default:
			return FieldType{Go: "int64", Proto: "int64", GORM: "bigint"}
		}
	case "number":
		switch format {
		case "float":
			return FieldType{Go: "float32", Proto: "float", GORM: "float"}
		case "double":
			return FieldType{Go: "float64", Proto: "double", GORM: "double"}
		default:
			return FieldType{Go: "float64", Proto: "double", GORM: "double"}
		}
	case "boolean":
		return FieldType{Go: "bool", Proto: "bool", GORM: "boolean"}
	default:
		return FieldType{Go: "string", Proto: "string", GORM: "text"}
	}
}
