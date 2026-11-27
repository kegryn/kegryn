package members

func ValidateUpdateRole(input UpdateRoleInput) error {
	switch input.Role {
	case RoleAdmin, RoleMember:
		return nil
	default:
		return ErrInvalidRole
	}
}
