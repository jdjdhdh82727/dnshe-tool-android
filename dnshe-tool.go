//go:build !android

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

const base = "https://api005.dnshe.com/index.php?m=domain_hub"

// Config holds the saved DNSHE credentials.
type Config struct {
	APIKey    string `json:"apiKey"`
	APISecret string `json:"apiSecret"`
	DDNSToken string `json:"ddnsToken"`
}

func configDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "dnshe-tool")
}

func configFile() string {
	return filepath.Join(configDir(), "config.json")
}

func loadConfig() Config {
	var c Config
	data, err := os.ReadFile(configFile())
	if err != nil {
		return c
	}
	_ = json.Unmarshal(data, &c)
	return c
}

func saveConfig(c Config) error {
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(configFile(), data, 0o600); err != nil {
		return err
	}
	return os.Chmod(configFile(), 0o600)
}

func getConfig() Config {
	return loadConfig()
}

var reader = bufio.NewReader(os.Stdin)

func prompt(question string) (string, error) {
	fmt.Print(question)
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func credentials() (map[string]string, error) {
	cfg := getConfig()

	apiKey := envOr("DNSHE_API_KEY", cfg.APIKey)
	apiSecret := envOr("DNSHE_API_SECRET", cfg.APISecret)

	if apiKey == "" || apiSecret == "" {
		return nil, fmt.Errorf("Not logged in. Run: dnshe-tool auth login")
	}

	return map[string]string{
		"X-API-Key":    apiKey,
		"X-API-Secret": apiSecret,
	}, nil
}

func parseData(value string) (any, error) {
	if value == "" {
		return nil, nil
	}
	var v any
	if err := json.Unmarshal([]byte(value), &v); err != nil {
		return nil, fmt.Errorf("--data must contain valid JSON")
	}
	return v, nil
}

type apiOptions struct {
	method  string
	params  map[string]string
	body    any
	auth    bool
	headers map[string]string
}

func api(endpoint, action string, opts apiOptions) (any, error) {
	method := opts.method
	if method == "" {
		method = http.MethodGet
	}

	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}

	q := u.Query()
	q.Set("endpoint", endpoint)
	if action != "" {
		q.Set("action", action)
	}
	for k, v := range opts.params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()

	var bodyReader io.Reader
	if opts.body != nil {
		data, err := json.Marshal(opts.body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, u.String(), bodyReader)
	if err != nil {
		return nil, err
	}

	for k, v := range opts.headers {
		req.Header.Set(k, v)
	}
	if opts.auth {
		creds, err := credentials()
		if err != nil {
			return nil, err
		}
		for k, v := range creds {
			req.Header.Set(k, v)
		}
	}
	if opts.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	text, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result any
	if err := json.Unmarshal(text, &result); err != nil {
		result = string(text)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(text))
	}

	if s, ok := result.(string); ok {
		fmt.Println(s)
	} else {
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	}

	return result, nil
}

var rootCmd = &cobra.Command{
	Use:           "dnshe-tool",
	Short:         "DNSHE Domain Hub API CLI",
	Version:       version,
	SilenceUsage:  true,
	SilenceErrors: true,
}

// ---------------- AUTH ----------------

var authCmd = &cobra.Command{Use: "auth", Short: "Authentication"}

var authLoginCmd = &cobra.Command{
	Use:   "login",
	Short: "Login and save DNSHE API credentials",
	RunE: func(cmd *cobra.Command, args []string) error {
		apiKey := os.Getenv("DNSHE_API_KEY")
		if apiKey == "" {
			var err error
			apiKey, err = prompt("DNSHE API Key: ")
			if err != nil {
				return err
			}
		}

		apiSecret := os.Getenv("DNSHE_API_SECRET")
		if apiSecret == "" {
			var err error
			apiSecret, err = prompt("DNSHE API Secret: ")
			if err != nil {
				return err
			}
		}

		ddnsToken := os.Getenv("DNSHE_DDNS_TOKEN")
		if ddnsToken == "" {
			var err error
			ddnsToken, err = prompt("DNSHE DDNS Token (optional): ")
			if err != nil {
				return err
			}
		}

		if apiKey == "" || apiSecret == "" {
			return fmt.Errorf("API key and secret are required.")
		}

		if err := saveConfig(Config{APIKey: apiKey, APISecret: apiSecret, DDNSToken: ddnsToken}); err != nil {
			return err
		}

		fmt.Println("DNSHE credentials saved.")
		return nil
	},
}

var authStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show local authentication status",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := getConfig()

		configured := func(key string) string {
			if key != "" {
				return "Configured"
			}
			return "Missing"
		}

		fmt.Println("DNSHE Authentication")
		fmt.Println("API Key:", configured(envOr("DNSHE_API_KEY", cfg.APIKey)))
		fmt.Println("API Secret:", configured(envOr("DNSHE_API_SECRET", cfg.APISecret)))
		fmt.Println("DDNS Token:", configured(envOr("DNSHE_DDNS_TOKEN", cfg.DDNSToken)))
		return nil
	},
}

var authLogoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Remove saved credentials",
	RunE: func(cmd *cobra.Command, args []string) error {
		_ = os.Remove(configFile())
		fmt.Println("Logged out. Saved credentials removed.")
		return nil
	},
}

// ---------------- DOMAINS ----------------

var domainsCmd = &cobra.Command{Use: "domains", Short: "Manage subdomains"}

var domainsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List subdomains",
	RunE: func(cmd *cobra.Command, args []string) error {
		search, _ := cmd.Flags().GetString("search")
		rootdomain, _ := cmd.Flags().GetString("rootdomain")
		status, _ := cmd.Flags().GetString("status")
		sortBy, _ := cmd.Flags().GetString("sort-by")
		sortDir, _ := cmd.Flags().GetString("sort-dir")
		perPage, _ := cmd.Flags().GetString("per-page")
		cursorID, _ := cmd.Flags().GetString("cursor-id")
		fields, _ := cmd.Flags().GetString("fields")

		_, err := api("subdomains", "list", apiOptions{
			auth: true,
			params: map[string]string{
				"search":      search,
				"rootdomain":  rootdomain,
				"status":      status,
				"sort_by":     sortBy,
				"sort_dir":    sortDir,
				"per_page":    perPage,
				"cursor_id":   cursorID,
				"fields":      fields,
			},
		})
		return err
	},
}

var domainsCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Register a subdomain",
	RunE: func(cmd *cobra.Command, args []string) error {
		subdomain, _ := cmd.Flags().GetString("subdomain")
		domain, _ := cmd.Flags().GetString("domain")
		var err error

		if subdomain == "" {
			subdomain, err = prompt("Subdomain: ")
			if err != nil {
				return err
			}
		}
		if domain == "" {
			domain, err = prompt("Root domain: ")
			if err != nil {
				return err
			}
		}

		_, err = api("subdomains", "create", apiOptions{
			method: http.MethodPost,
			auth:   true,
			body: map[string]any{
				"subdomain": subdomain,
				"domain":    domain,
			},
		})
		return err
	},
}

var domainsGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Get subdomain details and DNS records",
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := cmd.Flags().GetString("id")
		_, err := api("subdomains", "get", apiOptions{
			auth:   true,
			params: map[string]string{"subdomain_id": id},
		})
		return err
	},
}

var domainsRenewCmd = &cobra.Command{
	Use:   "renew",
	Short: "Renew a subdomain",
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := cmd.Flags().GetString("id")
		_, err := api("subdomains", "renew", apiOptions{
			method: http.MethodPost,
			auth:   true,
			body:   map[string]any{"subdomain_id": id},
		})
		return err
	},
}

var domainsDeleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete a subdomain",
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := cmd.Flags().GetString("id")
		yes, _ := cmd.Flags().GetBool("yes")

		if !yes {
			answer, err := prompt(fmt.Sprintf("Delete subdomain %s? (yes/no): ", id))
			if err != nil {
				return err
			}
			if strings.ToLower(answer) != "yes" {
				return nil
			}
		}

		_, err := api("subdomains", "delete", apiOptions{
			method: http.MethodPost,
			auth:   true,
			body:   map[string]any{"subdomain_id": id},
		})
		return err
	},
}

// ---------------- DNS RECORDS ----------------

var dnsCmd = &cobra.Command{Use: "dns", Short: "Manage DNS records"}

var dnsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List DNS records",
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := cmd.Flags().GetString("id")
		_, err := api("dns_records", "list", apiOptions{
			auth:   true,
			params: map[string]string{"subdomain_id": id},
		})
		return err
	},
}

var dnsCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create DNS record",
	RunE: func(cmd *cobra.Command, args []string) error {
		data, _ := cmd.Flags().GetString("data")

		body, err := parseData(data)
		if err != nil {
			return err
		}
		if body == nil {
			subdomainID, err := prompt("Subdomain ID: ")
			if err != nil {
				return err
			}
			recordType, err := prompt("Record type (A/AAAA/CNAME/MX/TXT/NS/SRV/CAA): ")
			if err != nil {
				return err
			}
			name, err := prompt("Record name (@ for root): ")
			if err != nil {
				return err
			}
			content, err := prompt("Record content: ")
			if err != nil {
				return err
			}
			body = map[string]any{
				"subdomain_id": subdomainID,
				"type":         recordType,
				"name":         name,
				"content":      content,
			}
		}

		_, err = api("dns_records", "create", apiOptions{
			method: http.MethodPost,
			auth:   true,
			body:   body,
		})
		return err
	},
}

var dnsUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Modify DNS record",
	RunE: func(cmd *cobra.Command, args []string) error {
		data, _ := cmd.Flags().GetString("data")

		body, err := parseData(data)
		if err != nil {
			return err
		}
		if body == nil {
			id, err := prompt("Record ID: ")
			if err != nil {
				return err
			}
			recordType, err := prompt("Record type: ")
			if err != nil {
				return err
			}
			content, err := prompt("Record content: ")
			if err != nil {
				return err
			}
			ttlStr, err := prompt("TTL: ")
			if err != nil {
				return err
			}
			ttl := 600
			if ttlStr != "" {
				if _, err := fmt.Sscanf(ttlStr, "%d", &ttl); err != nil {
					ttl = 600
				}
			}
			body = map[string]any{
				"id":      id,
				"type":    recordType,
				"content": content,
				"ttl":     ttl,
			}
		}

		_, err = api("dns_records", "modify", apiOptions{
			method: http.MethodPost,
			auth:   true,
			body:   body,
		})
		return err
	},
}

var dnsDeleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "Delete DNS record by ID or provider record ID",
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := cmd.Flags().GetString("id")
		recordID, _ := cmd.Flags().GetString("record-id")
		yes, _ := cmd.Flags().GetBool("yes")

		var body map[string]any
		if id != "" {
			body = map[string]any{"id": id}
		} else if recordID != "" {
			body = map[string]any{"record_id": recordID}
		} else {
			return fmt.Errorf("Provide --id or --record-id")
		}

		if !yes {
			answer, err := prompt("Delete this DNS record? (yes/no): ")
			if err != nil {
				return err
			}
			if strings.ToLower(answer) != "yes" {
				return nil
			}
		}

		_, err := api("dns_records", "delete", apiOptions{
			method: http.MethodPost,
			auth:   true,
			body:   body,
		})
		return err
	},
}

// ---------------- DDNS ----------------

var ddnsCmd = &cobra.Command{Use: "ddns", Short: "Dynamic DNS"}

var ddnsUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update dynamic IP",
	RunE: func(cmd *cobra.Command, args []string) error {
		ip, _ := cmd.Flags().GetString("ip")

		cfg := getConfig()
		token := envOr("DNSHE_DDNS_TOKEN", cfg.DDNSToken)
		if token == "" {
			return fmt.Errorf("Missing DNSHE DDNS token.")
		}

		headers := map[string]string{}
		var body any
		if ip != "" {
			headers["X-DDNS-Token"] = token
			body = map[string]any{"ip": ip}
		} else {
			headers["Authorization"] = "Bearer " + token
		}

		_, err := api("ddns", "update", apiOptions{
			method:  http.MethodPost,
			auth:    false,
			headers: headers,
			body:    body,
		})
		return err
	},
}

// ---------------- API KEYS ----------------

var keysCmd = &cobra.Command{Use: "keys", Short: "Manage API keys"}

var keysListCmd = &cobra.Command{
	Use:   "list",
	Short: "List API keys",
	RunE: func(cmd *cobra.Command, args []string) error {
		_, err := api("keys", "list", apiOptions{auth: true})
		return err
	},
}

var keysCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create an API key",
	RunE: func(cmd *cobra.Command, args []string) error {
		name, _ := cmd.Flags().GetString("name")
		whitelist, _ := cmd.Flags().GetString("whitelist")

		if name == "" {
			var err error
			name, err = prompt("Key name: ")
			if err != nil {
				return err
			}
		}

		_, err := api("keys", "create", apiOptions{
			method: http.MethodPost,
			auth:   true,
			body: map[string]any{
				"key_name":     name,
				"ip_whitelist": whitelist,
			},
		})
		return err
	},
}

func makeKeyActionCmd(action, short string, confirm bool) *cobra.Command {
	return &cobra.Command{
		Use:   action,
		Short: short,
		RunE: func(cmd *cobra.Command, args []string) error {
			id, _ := cmd.Flags().GetString("id")
			yes, _ := cmd.Flags().GetBool("yes")

			if confirm && !yes {
				answer, err := prompt("Delete API key? (yes/no): ")
				if err != nil {
					return err
				}
				if strings.ToLower(answer) != "yes" {
					return nil
				}
			}

			_, err := api("keys", action, apiOptions{
				method: http.MethodPost,
				auth:   true,
				body:   map[string]any{"key_id": id},
			})
			return err
		},
	}
}

// ---------------- DOMAIN GIFTS ----------------

var giftsCmd = &cobra.Command{Use: "domain-gifts", Short: "Domain gifts"}

var giftsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List domain gifts",
	RunE: func(cmd *cobra.Command, args []string) error {
		_, err := api("gifts", "list", apiOptions{auth: true})
		return err
	},
}

var giftsInitiateCmd = &cobra.Command{
	Use:   "initiate",
	Short: "Initiate a domain gift",
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := cmd.Flags().GetString("id")
		_, err := api("gifts", "initiate", apiOptions{
			method: http.MethodPost,
			auth:   true,
			body:   map[string]any{"subdomain_id": id},
		})
		return err
	},
}

var giftsAcceptCmd = &cobra.Command{
	Use:   "accept",
	Short: "Accept a domain gift",
	RunE: func(cmd *cobra.Command, args []string) error {
		code, _ := cmd.Flags().GetString("code")
		if code == "" {
			var err error
			code, err = prompt("Gift code: ")
			if err != nil {
				return err
			}
		}

		_, err := api("gifts", "accept", apiOptions{
			method: http.MethodPost,
			auth:   true,
			body:   map[string]any{"code": code},
		})
		return err
	},
}

var giftsCancelCmd = &cobra.Command{
	Use:   "cancel",
	Short: "Cancel a domain gift",
	RunE: func(cmd *cobra.Command, args []string) error {
		id, _ := cmd.Flags().GetString("id")
		_, err := api("gifts", "cancel", apiOptions{
			method: http.MethodPost,
			auth:   true,
			body:   map[string]any{"gift_id": id},
		})
		return err
	},
}

// ---------------- QUOTA ----------------

var quotaCmd = &cobra.Command{
	Use:   "quota",
	Short: "Show account quota",
	RunE: func(cmd *cobra.Command, args []string) error {
		_, err := api("quota", "", apiOptions{auth: true})
		return err
	},
}

// ---------------- WHOIS ----------------

var whoisCmd = &cobra.Command{
	Use:   "whois",
	Short: "Look up domain WHOIS information",
	RunE: func(cmd *cobra.Command, args []string) error {
		domain, _ := cmd.Flags().GetString("domain")
		_, err := api("whois", "", apiOptions{
			auth:   false,
			params: map[string]string{"domain": domain},
		})
		return err
	},
}

func init() {
	rootCmd.Flags().BoolP("version", "v", false, "version for dnshe-tool")

	// AUTH
	authCmd.AddCommand(authLoginCmd, authStatusCmd, authLogoutCmd)

	// DOMAINS
	domainsListCmd.Flags().String("search", "", "")
	domainsListCmd.Flags().String("rootdomain", "", "")
	domainsListCmd.Flags().String("status", "", "")
	domainsListCmd.Flags().String("sort-by", "", "")
	domainsListCmd.Flags().String("sort-dir", "", "")
	domainsListCmd.Flags().String("per-page", "", "")
	domainsListCmd.Flags().String("cursor-id", "", "")
	domainsListCmd.Flags().String("fields", "", "")

	domainsCreateCmd.Flags().String("subdomain", "", "")
	domainsCreateCmd.Flags().String("domain", "", "")

	domainsGetCmd.Flags().String("id", "", "Subdomain ID")
	_ = domainsGetCmd.MarkFlagRequired("id")

	domainsRenewCmd.Flags().String("id", "", "Subdomain ID")
	_ = domainsRenewCmd.MarkFlagRequired("id")

	domainsDeleteCmd.Flags().String("id", "", "Subdomain ID")
	domainsDeleteCmd.Flags().Bool("yes", false, "Skip confirmation")
	_ = domainsDeleteCmd.MarkFlagRequired("id")

	domainsCmd.AddCommand(domainsListCmd, domainsCreateCmd, domainsGetCmd, domainsRenewCmd, domainsDeleteCmd)

	// DNS
	dnsListCmd.Flags().String("id", "", "Subdomain ID")
	_ = dnsListCmd.MarkFlagRequired("id")

	dnsCreateCmd.Flags().String("data", "", "JSON request body")
	dnsUpdateCmd.Flags().String("data", "", "JSON request body")

	dnsDeleteCmd.Flags().String("id", "", "Record ID")
	dnsDeleteCmd.Flags().String("record-id", "", "Provider record ID")
	dnsDeleteCmd.Flags().Bool("yes", false, "Skip confirmation")

	dnsCmd.AddCommand(dnsListCmd, dnsCreateCmd, dnsUpdateCmd, dnsDeleteCmd)

	// DDNS
	ddnsUpdateCmd.Flags().String("ip", "", "IP address")
	ddnsCmd.AddCommand(ddnsUpdateCmd)

	// KEYS
	keysCreateCmd.Flags().String("name", "", "Key name")
	keysCreateCmd.Flags().String("whitelist", "", "IP whitelist")

	keysRegenerate := makeKeyActionCmd("regenerate", "Regenerate an API key", false)
	keysRegenerate.Flags().String("id", "", "Key ID")
	_ = keysRegenerate.MarkFlagRequired("id")

	keysDelete := makeKeyActionCmd("delete", "Delete an API key", true)
	keysDelete.Flags().String("id", "", "Key ID")
	keysDelete.Flags().Bool("yes", false, "Skip confirmation")
	_ = keysDelete.MarkFlagRequired("id")

	keysCmd.AddCommand(keysListCmd, keysCreateCmd, keysRegenerate, keysDelete)

	// GIFTS
	giftsInitiateCmd.Flags().String("id", "", "Subdomain ID")
	_ = giftsInitiateCmd.MarkFlagRequired("id")

	giftsAcceptCmd.Flags().String("code", "", "Gift code")

	giftsCancelCmd.Flags().String("id", "", "Gift ID")
	_ = giftsCancelCmd.MarkFlagRequired("id")

	giftsCmd.AddCommand(giftsListCmd, giftsInitiateCmd, giftsAcceptCmd, giftsCancelCmd)

	// WHOIS
	whoisCmd.Flags().String("domain", "", "Domain name")
	_ = whoisCmd.MarkFlagRequired("domain")

	rootCmd.AddCommand(authCmd, domainsCmd, dnsCmd, ddnsCmd, keysCmd, giftsCmd, quotaCmd, whoisCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "\nDNSHE Error: %v\n", err)
		os.Exit(1)
	}
}
