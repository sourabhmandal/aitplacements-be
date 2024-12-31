package auth

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"

	"github.com/coreos/go-oidc"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt"
	"golang.org/x/oauth2"
)

func NewAuthHandler(cognitoClientID, cognitoClientSecret, cognitoRedirectUri, cognitoIssuer, frontendCallbackUrl string) AuthHandler {
  var err error
    // Initialize OIDC provider
    provider, err := oidc.NewProvider(context.Background(), cognitoIssuer)
    if err != nil {
        log.Fatalf("Failed to create OIDC provider: %v", err)
    }

    // Set up OAuth2 config
    oauth2Config := oauth2.Config{
        ClientID:     cognitoClientID,
        ClientSecret: cognitoClientSecret,
        RedirectURL:  cognitoRedirectUri,
        Endpoint:     provider.Endpoint(),
        Scopes:       []string{oidc.ScopeOpenID,"email","openid","phone"},
    }

	return &authHandler{
    provider: provider,
    oauth2Config: oauth2Config,
    frontendCallbackUrl: frontendCallbackUrl,
  }
}


type ClaimsPage struct {
  AccessToken string
  Claims      jwt.MapClaims
}

func (h *authHandler) Login(c *gin.Context) {
  // Replace with a secure random string in production
  state := "state" 
  url := h.oauth2Config.AuthCodeURL(state, oauth2.AccessTypeOffline)

  fmt.Println(url)

  // Redirect to the provider to start the OAuth flow
  c.Redirect(http.StatusFound, url)
}

func (h *authHandler) Logout(c *gin.Context) {
  // Here, you would clear the session or cookie if stored.
  c.Redirect(http.StatusFound, "/")
}


func  (h *authHandler) Callback(c *gin.Context) {
  ctx := context.Background()
  code := c.Request.URL.Query().Get("code")

  // Exchange the authorization code for a token
  rawToken, err := h.oauth2Config.Exchange(ctx, code)
  if err != nil {
    http.Error(c.Writer, "Failed to exchange token: " + err.Error(), http.StatusInternalServerError)
    return
  }
  tokenString := rawToken.AccessToken

  // Parse the token (do signature verification for your use case in production)
  // token, _, err := new(jwt.Parser).ParseUnverified(tokenString, jwt.MapClaims{})
  // if err != nil {
  //     fmt.Printf("Error parsing token: %v\n", err)
  //     return
  // }

  // Check if the token is valid and extract claims
  // claims, ok := token.Claims.(jwt.MapClaims)
  // if !ok {
  //     http.Error(c.Writer, "Invalid claims", http.StatusBadRequest)
  //     return
  // }

  frontendBaseUrl, err := url.Parse(h.frontendCallbackUrl)
  if err != nil {
    http.Error(c.Writer, "Failed to exchange token: " + err.Error(), http.StatusInternalServerError)
    return
  }

  c.SetCookie("AccessToken", tokenString, 3600, "/", frontendBaseUrl.Host, true, true)
  c.Redirect(http.StatusFound, h.frontendCallbackUrl)
}



type AuthHandler interface {
	Login(c *gin.Context)
  Logout(c *gin.Context)
  Callback(c *gin.Context)
}

type authHandler struct {
  provider *oidc.Provider
  oauth2Config oauth2.Config
  frontendCallbackUrl string
}
