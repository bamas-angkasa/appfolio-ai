package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL, HTTPAddr, WebOrigin, OrganizationID                      string
	AttachmentRoot                                                        string
	ManagerToken, StaffToken                                              string
	AppFolioBaseURL, AppFolioClientID, AppFolioClientSecret, AppFolioMode string
	PageSize                                                              int
	Timeout                                                               time.Duration
	SavedReportUUIDs                                                      map[string]string
}

func Load() (Config, error) {
	pageSize, err := strconv.Atoi(value("APPFOLIO_PAGE_SIZE", "5000"))
	if err != nil || pageSize < 1 || pageSize > 5000 {
		return Config{}, fmt.Errorf("APPFOLIO_PAGE_SIZE must be 1..5000")
	}
	timeout, err := time.ParseDuration(value("APPFOLIO_TIMEOUT", "30s"))
	if err != nil {
		return Config{}, err
	}
	c := Config{DatabaseURL: os.Getenv("DATABASE_URL"), HTTPAddr: value("HTTP_ADDR", ":8080"), WebOrigin: value("WEB_ORIGIN", "http://localhost:3000"), AppFolioBaseURL: os.Getenv("APPFOLIO_BASE_URL"), AppFolioClientID: os.Getenv("APPFOLIO_CLIENT_ID"), AppFolioClientSecret: os.Getenv("APPFOLIO_CLIENT_SECRET"), PageSize: pageSize, Timeout: timeout, SavedReportUUIDs: savedReportUUIDs()}
	c.AppFolioMode = value("APPFOLIO_MODE", "official")
	if c.AppFolioMode != "official" && c.AppFolioMode != "fixtures" {
		return Config{}, fmt.Errorf("APPFOLIO_MODE must be official or fixtures")
	}
	c.OrganizationID = value("APP_ORGANIZATION_ID", "00000000-0000-0000-0000-000000000001")
	c.AttachmentRoot = value("APPFOLIO_ATTACHMENT_DIR", "/data/attachments")
	c.ManagerToken, c.StaffToken = os.Getenv("APP_MANAGER_TOKEN"), os.Getenv("APP_STAFF_TOKEN")
	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if len(c.ManagerToken) < 24 || len(c.StaffToken) < 24 {
		return Config{}, fmt.Errorf("APP_MANAGER_TOKEN and APP_STAFF_TOKEN must be at least 24 characters")
	}
	return c, nil
}

func value(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func savedReportUUIDs() map[string]string {
	keys := []string{"BUILD_REVIEW_PROPERTIES_ASSOCIATIONS", "BUILD_REVIEW_OWNERS", "BUILD_REVIEW_HOMEOWNER_DIRECTORY", "BUILD_REVIEW_RENT_ROLL", "BUILD_REVIEW_RENT_ROLL_ITEMIZED", "BUILD_REVIEW_RENTABLE_ITEMS", "BUILD_REVIEW_SECURITY_DEPOSITS", "BUILD_REVIEW_TENANT_LATE_FEES", "BUILD_REVIEW_VENDORS", "SMART_MAINTENANCE_PROPERTY_DIRECTORY", "URGENT_WO", "OLD_WO", "COPY_OF_OLD_WO", "MAINTENANCE_BILL_DETAIL", "FINANCIAL_REVIEW_TENANT_BALANCES", "FINANCIAL_REVIEW_TENANT_PREPAYMENTS"}
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		registryKey := strings.ToLower(key)
		out[registryKey] = os.Getenv("APPFOLIO_SAVED_" + key + "_UUID")
	}
	return out
}
