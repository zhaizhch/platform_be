package types

import "fmt"

// GetJobKeyByReq gets the key for the request.
func GetJobKeyByReq(req *Request) string {
	return fmt.Sprintf("%s/%s", req.Namespace, req.JobName)
}
