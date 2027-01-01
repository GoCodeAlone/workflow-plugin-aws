package awscreds

import (
	"fmt"
	"strings"
)

// Validate checks the selected credential source before any SDK default-chain
// resolution. Empty source intentionally retains the documented legacy default
// chain or a complete explicitly supplied key pair. The host's env resolver
// may deliver a complete resolved pair as well as an empty default-chain input.
func (c CredInput) Validate() error {
	pair := strings.TrimSpace(c.AccessKey) != "" && strings.TrimSpace(c.SecretKey) != ""
	anyKey := c.AccessKey != "" || c.SecretKey != "" || c.SessionToken != ""
	if anyKey && !pair {
		return fmt.Errorf("aws creds: incomplete access key and secret key pair")
	}
	roleFields := c.RoleARN != "" || c.ExternalID != "" || c.SessionName != ""
	switch c.Source {
	case "", "env":
		if c.Profile != "" || roleFields {
			return fmt.Errorf("aws creds: conflicting fields for default or env credential source")
		}
	case "static":
		if !pair {
			return fmt.Errorf("aws creds: static source requires a complete access key and secret key pair")
		}
		if c.Profile != "" || roleFields {
			return fmt.Errorf("aws creds: conflicting fields for static credential source")
		}
	case "profile":
		if anyKey || roleFields {
			return fmt.Errorf("aws creds: conflicting fields for profile credential source")
		}
	case "role_arn":
		if strings.TrimSpace(c.RoleARN) == "" {
			return fmt.Errorf("aws creds: role_arn source requires non-empty RoleARN")
		}
		if c.Profile != "" {
			return fmt.Errorf("aws creds: conflicting profile for role_arn credential source")
		}
	default:
		return fmt.Errorf("aws creds: unsupported credential source")
	}
	return nil
}

// DecodeCredentialBlock validates the raw credential shape before its values
// become strings. Empty and omitted blocks preserve the documented absence
// semantics; malformed present values cannot silently become default chain.
func DecodeCredentialBlock(config map[string]any, region string) (CredInput, bool, error) {
	c := CredInput{Region: region}
	raw, exists := config["credentials"]
	if !exists {
		return c, false, nil
	}
	fields, ok := raw.(map[string]any)
	if !ok {
		return CredInput{}, false, fmt.Errorf("aws creds: credentials must be an object")
	}
	targets := map[string]*string{
		"type":         &c.Source,
		"accessKey":    &c.AccessKey,
		"secretKey":    &c.SecretKey,
		"sessionToken": &c.SessionToken,
		"profile":      &c.Profile,
		"roleArn":      &c.RoleARN,
		"externalId":   &c.ExternalID,
		"sessionName":  &c.SessionName,
	}
	for key, value := range fields {
		dst, known := targets[key]
		if !known {
			return CredInput{}, false, fmt.Errorf("aws creds: unsupported credential field")
		}
		s, ok := value.(string)
		if !ok {
			return CredInput{}, false, fmt.Errorf("aws creds: credential fields must be strings")
		}
		*dst = s
	}
	return c, len(fields) > 0, nil
}

// DecodeProviderCredentials retains the intentional legacy top-level access
// key pair and typed nested source declaration. It never combines one key
// from a nested block with the other from the legacy block. Both declarations
// may carry the same complete resolved key pair (host compatibility); distinct
// or incomplete declarations are refused before SDK resolution.
func DecodeProviderCredentials(config map[string]any, region string) (CredInput, error) {
	legacy := CredInput{Region: region}
	for key, dst := range map[string]*string{"access_key_id": &legacy.AccessKey, "secret_access_key": &legacy.SecretKey} {
		if raw, exists := config[key]; exists {
			s, ok := raw.(string)
			if !ok {
				return CredInput{}, fmt.Errorf("aws creds: legacy credential fields must be strings")
			}
			*dst = s
		}
	}
	if err := legacy.Validate(); err != nil {
		return CredInput{}, err
	}
	nested, present, err := DecodeCredentialBlock(config, region)
	if err != nil {
		return CredInput{}, err
	}
	if !present {
		return legacy, nil
	}
	fields := config["credentials"].(map[string]any)
	_, accessDeclared := fields["accessKey"]
	_, secretDeclared := fields["secretKey"]
	_, sessionDeclared := fields["sessionToken"]
	if accessDeclared || secretDeclared || sessionDeclared {
		if legacy.AccessKey != "" && (nested.AccessKey != legacy.AccessKey || nested.SecretKey != legacy.SecretKey) {
			return CredInput{}, fmt.Errorf("aws creds: conflicting legacy and nested credential key pairs")
		}
	} else {
		nested.AccessKey = legacy.AccessKey
		nested.SecretKey = legacy.SecretKey
	}
	if err := nested.Validate(); err != nil {
		return CredInput{}, err
	}
	return nested, nil
}

// DecodeCredentialReference validates a reference's raw shape without
// resolving it or changing the owning module registry's precedence rules.
func DecodeCredentialReference(config map[string]any) (string, error) {
	value, exists := config["credentials_ref"]
	if !exists {
		return "", nil
	}
	ref, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("aws creds: credentials_ref must be a string")
	}
	return ref, nil
}
