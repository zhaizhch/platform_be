package types

import (
	"testing"

	"bjuci/proto/demo/common"
	"github.com/stretchr/testify/assert"
)

func TestValidateHeaderWithClusterZone(t *testing.T) {
	var err error
	h := &common.Header{Context: &common.Context{}}
	err = ValidateHeaderWithClusterZone(&HeaderValidator{Header: h})
	assert.Nil(t, err)

	err = ValidateHeaderWithClusterZone(&HeaderValidator{Header: NewHeader(NewUUID().String(), NewUUID().String(), 1000)})
	assert.Nil(t, err)

	err = ValidateHeaderWithClusterZone(&HeaderValidator{Header: NewHeader(NewUUID().String(), NewUUID().String(), 1000), CheckUID: true, CheckPset: true, CheckProj: true})
	assert.Nil(t, err)

	err = ValidateHeaderWithClusterZone(&HeaderValidator{Header: NewHeader(NewUUID().String(), NewUUID().String(), 1000), CheckUID: true, CheckPset: true, CheckProj: true, CheckAlias: true})
	assert.Error(t, err)

	h.Context.ClusterId = NewUUID().String()
	err = ValidateHeaderWithClusterZone(&HeaderValidator{Header: h, CheckClusterID: true})
	assert.Nil(t, err)

	h.Context = &common.Context{}
	err = ValidateHeaderWithClusterZone(&HeaderValidator{Header: h, CheckClusterID: true})
	assert.Error(t, err)
}
