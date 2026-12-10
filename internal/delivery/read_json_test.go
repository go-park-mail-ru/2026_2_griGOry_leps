package delivery

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadJSONMixedCaseLogin(t *testing.T) {
	var req loginRequest
	err := readJSON(strings.NewReader(`{"LOGIN":"old","LoGin":"User","Pa\u017fSword":"Secret"}`), &req)
	require.NoError(t, err)
	require.Equal(t, loginRequest{Login: "User", Password: "Secret"}, req)
}

func TestReadSingleJSONMixedCaseNestedOrder(t *testing.T) {
	var req createOrderRequest
	err := readSingleJSON(strings.NewReader(`{
		"DeLiVeRy":{"BY_SELLER":[{"SeLLeR_Id":42,"METHOD":"Pickup"}]},
		"RECIPIENT":{"FiRsT_NaMe":"Анна"}
	}`), &req)
	require.NoError(t, err)
	require.Equal(t, []sellerDeliveryJSON{{SellerID: 42, Method: "Pickup"}}, req.Delivery.BySeller)
	require.Equal(t, "Анна", req.Recipient.FirstName)
}

func TestReadSingleJSONPreservesOnlineconfValueKeys(t *testing.T) {
	var req entryPatchRequest
	err := readSingleJSON(strings.NewReader(`{"VaLuE":{"Key":1,"key":2}}`), &req)
	require.NoError(t, err)
	require.JSONEq(t, `{"Key":1,"key":2}`, string(req.Value))
}
