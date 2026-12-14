package config

// Azure Boards view (fork addition, KeveenMenezes/gh-dash branch boards): a fourth view in the `s` cycle,
// PRs → Issues → Boards, listing Azure DevOps work items. It shows only when boardsSections is configured.

const BoardsView ViewType = "boards"

// BoardsSectionConfig: Filters is a WIQL condition (the WHERE clause, without the project), or a whole
// "SELECT … FROM WorkItems …" query.
type BoardsSectionConfig struct {
	Title   string
	Filters string
	Limit   *int `yaml:"limit,omitempty"`
}

func (cfg BoardsSectionConfig) ToSectionConfig() SectionConfig {
	t := BoardsView
	return SectionConfig{Title: cfg.Title, Filters: cfg.Filters, Limit: cfg.Limit, Type: &t}
}

// AzureConfig: empty fields fall back to the `az devops configure` defaults.
type AzureConfig struct {
	Organization string `yaml:"organization,omitempty"`
	Project      string `yaml:"project,omitempty"`
}

func (cfg *Config) BoardsEnabled() bool {
	return cfg != nil && len(cfg.BoardsSections) > 0
}
