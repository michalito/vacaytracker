package dto

import (
	"regexp"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

// browserEmail is what browsers accept in an email field, such as the one in the login form:
// https://html.spec.whatwg.org/multipage/input.html#valid-e-mail-address
var browserEmail = regexp.MustCompile("^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@" + domainLabel + `(?:\.` + domainLabel + ")*$")

const domainLabel = "[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?"

// The rule "email" takes more than that, for example quotes and letters outside ASCII. Somebody with
// such an address could not sign in.
func init() {
	err := binding.Validator.Engine().(*validator.Validate).RegisterValidation("browser_email", func(field validator.FieldLevel) bool {
		return browserEmail.MatchString(field.Field().String())
	})
	if err != nil {
		panic(err)
	}
}
