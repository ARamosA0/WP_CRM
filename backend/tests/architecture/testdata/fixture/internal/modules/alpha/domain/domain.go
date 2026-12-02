// Package domain is the domain of the alpha module. It imports another
// module on purpose: the only production violation of the fixture (R1).
package domain

import _ "example.com/fixture/internal/modules/beta/domain"
