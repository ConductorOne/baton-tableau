package tableaumock

import (
	"fmt"
	"net/http"
)

type APIError struct {
	Status  int
	Code    string
	Summary string
	Detail  string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("tableau %d %s: %s: %s", e.Status, e.Code, e.Summary, e.Detail)
}

const (
	summaryBadRequest   = "Bad Request"
	summaryUnauthorized = "Unauthorized Access"
	summaryForbidden    = "Forbidden"
	summaryNotFound     = "Resource Not Found"
	summaryConflict     = "Resource Conflict"
	summarySignin       = "Signin Error"
	summaryNotAllowed   = "Method Not Allowed"

	payloadMalformed = "Payload is either malformed or incomplete"
)

func newAPIError(status int, code, summary, detail string) *APIError {
	return &APIError{Status: status, Code: code, Summary: summary, Detail: detail}
}

func errNoCredentials() *APIError {
	return newAPIError(http.StatusUnauthorized, "401000", summaryUnauthorized, "No authentication credentials were provided.")
}

func errInvalidCredentials() *APIError {
	return newAPIError(http.StatusUnauthorized, "401002", summaryUnauthorized, "Invalid authentication credentials were provided.")
}

func errSignin(detail string) *APIError {
	return newAPIError(http.StatusUnauthorized, "401001", summarySignin, detail)
}

func errBadRequest(detail string) *APIError {
	return newAPIError(http.StatusBadRequest, "400000", summaryBadRequest, detail)
}

func errMissingUser() *APIError {
	return errBadRequest(payloadMalformed + ". (0x5CE10192 : Missing user information in the request.)")
}

func errUnknownVersion(version string) *APIError {
	return newAPIError(http.StatusNotFound, "404001", summaryNotFound, fmt.Sprintf("Version '%s' is not a valid version of the API.", version))
}

func errUnknownRoute() *APIError {
	return newAPIError(http.StatusNotFound, "404003", summaryNotFound, "Unknown resource specified in URI.")
}

func errMethodNotAllowed(method string) *APIError {
	return newAPIError(http.StatusMethodNotAllowed, "405000", summaryNotAllowed, fmt.Sprintf("The HTTP method '%s' is not supported for the given resource", method))
}

func errNotFound(code, kind, id string) *APIError {
	return newAPIError(http.StatusNotFound, code, summaryNotFound, fmt.Sprintf("%s '%s' could not be found.", kind, id))
}

func errSiteNotFound(id string) *APIError     { return errNotFound("404000", "Site", id) }
func errUserNotFound(id string) *APIError     { return errNotFound("404002", "User", id) }
func errProjectNotFound(id string) *APIError  { return errNotFound("404005", "Project", id) }
func errWorkbookNotFound(id string) *APIError { return errNotFound("404006", "Workbook", id) }
func errViewNotFound(id string) *APIError     { return errNotFound("404011", "View", id) }
func errGroupNotFound(id string) *APIError    { return errNotFound("404012", "Group", id) }

func errInvalidSiteRole(role string) *APIError {
	return newAPIError(http.StatusBadRequest, "400013", summaryBadRequest,
		fmt.Sprintf("Invalid site role: '%s' is malformed or is not a supported user role in this version of Tableau. (0x5CE10192)", role))
}

func errUserExists(name, siteID string) *APIError {
	return newAPIError(http.StatusConflict, "409017", summaryConflict, fmt.Sprintf("User '%s' was already added to site '%s'", name, siteID))
}

func errAlreadyMember(userID, groupID string) *APIError {
	return newAPIError(http.StatusConflict, "409011", summaryConflict, fmt.Sprintf("The user '%s' is already a member of the group '%s'", userID, groupID))
}

func errGroupNameConflict(name string) *APIError {
	return newAPIError(http.StatusConflict, "409009", summaryConflict, fmt.Sprintf("A group with the name '%s' already exists.", name))
}

func errAllUsersImmutable() *APIError {
	return newAPIError(http.StatusBadRequest, "403040", summaryBadRequest, "The All Users group cannot be modified. (0x5CE10192)")
}

func errCapabilityNotFound(capability, mode string) *APIError {
	return newAPIError(http.StatusNotFound, "404013", summaryNotFound, fmt.Sprintf("Capability '%s' with mode '%s' could not be found.", capability, mode))
}

func errViewPermissionsInherited(viewID string) *APIError {
	return newAPIError(http.StatusForbidden, "403096", summaryForbidden, fmt.Sprintf(
		"Permissions for view '%s' cannot be changed because they are currently inherited from the parent workbook. "+
			"View permissions can be changed if the parent workbook has its tab display option set to 'Hide Tabs'.", viewID))
}

func errPageSizeTooLarge(raw string) *APIError {
	return newAPIError(http.StatusForbidden, "403014", summaryForbidden, fmt.Sprintf("The page size given '%s', is greater than the max page size of '%d'.", raw, maxPageSize))
}

func errInvalidPageSize(raw, reason string) *APIError {
	return newAPIError(http.StatusBadRequest, "400007", summaryBadRequest, fmt.Sprintf("Invalid page size '%s'. (0xB4EAB088 : %s)", raw, reason))
}

func errInvalidPageNumber(raw, reason string) *APIError {
	return newAPIError(http.StatusBadRequest, "400006", summaryBadRequest, fmt.Sprintf("Invalid page number '%s'. (0xB4EAB088 : %s)", raw, reason))
}

func errFilterKey(reason string) *APIError {
	return newAPIError(http.StatusBadRequest, "400065", summaryBadRequest,
		"The filter query contains a key which is not recognized for this api version. (0xB4EAB088 : "+reason+")")
}

func errFilterOperator(key string) *APIError {
	return newAPIError(http.StatusBadRequest, "400065", summaryBadRequest, fmt.Sprintf(
		"The filter query contains an operator associated with the key '%s' which is unknown for this api version. (0xB4EAB088 : Unknown operator used in filter)", key))
}
