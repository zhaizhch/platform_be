package types

// ElasticSearchSearchPattern using in ElasticSearch index search
const ElasticSearchSearchPattern = "*"

// SearchPattern Search ElasticSearch Index use regular expression
func SearchPattern(indexPrefix string) string {
	return indexPrefix + ElasticSearchSearchPattern
}
