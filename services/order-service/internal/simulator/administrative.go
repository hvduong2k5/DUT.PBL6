package simulator

import "github.com/omamx/order-service/internal/administrative"

func (s *Simulator) adminValidator() administrative.AdministrativeValidator {
	return administrative.DefaultValidator()
}
