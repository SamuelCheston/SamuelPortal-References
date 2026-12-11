package refsync

import "regexp"

type framework struct {
	pattern *regexp.Regexp
	name    string
}

var goFrameworks = []framework{
	{regexp.MustCompile(`(?i)^github\.com\/gin-gonic\/gin(?:\/|$)`), "Gin"},
	{regexp.MustCompile(`(?i)^github\.com\/labstack\/echo(?:\/|$)`), "Echo"},
	{regexp.MustCompile(`(?i)^github\.com\/gofiber\/fiber(?:\/|$)`), "Fiber"},
	{regexp.MustCompile(`(?i)^github\.com\/go-chi\/chi(?:\/|$)`), "Chi"},
	{regexp.MustCompile(`(?i)^github\.com\/gorilla\/mux(?:\/|$)`), "Gorilla Mux"},
	{regexp.MustCompile(`(?i)^github\.com\/gorilla\/websocket(?:\/|$)`), "Gorilla WebSocket"},
	{regexp.MustCompile(`(?i)^gorm\.io\/gorm(?:\/|$)`), "GORM"},
	{regexp.MustCompile(`(?i)^github\.com\/go-webauthn\/webauthn(?:\/|$)`), "WebAuthn"},
	{regexp.MustCompile(`(?i)^github\.com\/spf13\/cobra(?:\/|$)`), "Cobra"},
	{regexp.MustCompile(`(?i)^github\.com\/spf13\/viper(?:\/|$)`), "Viper"},
	{regexp.MustCompile(`(?i)^github\.com\/charmbracelet\/bubbletea(?:\/|$)`), "Bubble Tea"},
	{regexp.MustCompile(`(?i)^github\.com\/rivo\/tview(?:\/|$)`), "tview"},
	{regexp.MustCompile(`(?i)^github\.com\/gdamore\/tcell(?:\/|$)`), "tcell"},
	{regexp.MustCompile(`(?i)^github\.com\/sony\/gobreaker(?:\/|$)`), "gobreaker"},
}

var jsFrameworks = []framework{
	{regexp.MustCompile(`(?i)^next$`), "Next.js"},
	{regexp.MustCompile(`(?i)^react$`), "React"},
	{regexp.MustCompile(`(?i)^react-dom$`), "React DOM"},
	{regexp.MustCompile(`(?i)^vue$`), "Vue"},
	{regexp.MustCompile(`(?i)^nuxt$`), "Nuxt"},
	{regexp.MustCompile(`(?i)^@sveltejs\/kit$`), "SvelteKit"},
	{regexp.MustCompile(`(?i)^svelte$`), "Svelte"},
	{regexp.MustCompile(`(?i)^@angular\/core$`), "Angular"},
	{regexp.MustCompile(`(?i)^express$`), "Express"},
	{regexp.MustCompile(`(?i)^fastify$`), "Fastify"},
	{regexp.MustCompile(`(?i)^koa$`), "Koa"},
	{regexp.MustCompile(`(?i)^@nestjs\/core$`), "NestJS"},
	{regexp.MustCompile(`(?i)^electron$`), "Electron"},
	{regexp.MustCompile(`(?i)^react-native$`), "React Native"},
	{regexp.MustCompile(`(?i)^@tauri-apps\/api$`), "Tauri"},
}

var jsTooling = []framework{
	{regexp.MustCompile(`(?i)^typescript$`), "TypeScript"},
	{regexp.MustCompile(`(?i)^vite$`), "Vite"},
	{regexp.MustCompile(`(?i)^@vitejs\/plugin-react$`), "Vite React plugin"},
	{regexp.MustCompile(`(?i)^webpack$`), "webpack"},
	{regexp.MustCompile(`(?i)^rollup$`), "Rollup"},
	{regexp.MustCompile(`(?i)^esbuild$`), "esbuild"},
	{regexp.MustCompile(`(?i)^tsup$`), "tsup"},
	{regexp.MustCompile(`(?i)^eslint$`), "ESLint"},
	{regexp.MustCompile(`(?i)^oxlint$`), "oxlint"},
	{regexp.MustCompile(`(?i)^prettier$`), "Prettier"},
	{regexp.MustCompile(`(?i)^vitest$`), "Vitest"},
	{regexp.MustCompile(`(?i)^jest$`), "Jest"},
	{regexp.MustCompile(`(?i)^@playwright\/test$`), "Playwright"},
}

var rustFrameworks = []framework{
	{regexp.MustCompile(`(?i)^axum$`), "Axum"},
	{regexp.MustCompile(`(?i)^actix-web$`), "Actix Web"},
	{regexp.MustCompile(`(?i)^rocket$`), "Rocket"},
	{regexp.MustCompile(`(?i)^warp$`), "Warp"},
	{regexp.MustCompile(`(?i)^tokio$`), "Tokio"},
	{regexp.MustCompile(`(?i)^sqlx$`), "SQLx"},
	{regexp.MustCompile(`(?i)^diesel$`), "Diesel"},
	{regexp.MustCompile(`(?i)^tonic$`), "Tonic"},
	{regexp.MustCompile(`(?i)^tower$`), "Tower"},
}

var pythonFrameworks = []framework{
	{regexp.MustCompile(`(?i)^django$`), "Django"},
	{regexp.MustCompile(`(?i)^flask$`), "Flask"},
	{regexp.MustCompile(`(?i)^fastapi$`), "FastAPI"},
	{regexp.MustCompile(`(?i)^starlette$`), "Starlette"},
	{regexp.MustCompile(`(?i)^uvicorn$`), "Uvicorn"},
	{regexp.MustCompile(`(?i)^gunicorn$`), "Gunicorn"},
	{regexp.MustCompile(`(?i)^celery$`), "Celery"},
	{regexp.MustCompile(`(?i)^sqlalchemy$`), "SQLAlchemy"},
	{regexp.MustCompile(`(?i)^pydantic$`), "Pydantic"},
	{regexp.MustCompile(`(?i)^scrapy$`), "Scrapy"},
}

var pythonTooling = []framework{
	{regexp.MustCompile(`(?i)^setuptools$`), "setuptools"},
	{regexp.MustCompile(`(?i)^hatchling$`), "hatchling"},
	{regexp.MustCompile(`(?i)^poetry-core$`), "Poetry"},
	{regexp.MustCompile(`(?i)^maturin$`), "maturin"},
	{regexp.MustCompile(`(?i)^uv$`), "uv"},
	{regexp.MustCompile(`(?i)^pip$`), "pip"},
}

var phpFrameworks = []framework{
	{regexp.MustCompile(`(?i)^laravel\/framework$`), "Laravel"},
	{regexp.MustCompile(`(?i)^symfony\/framework-bundle$`), "Symfony"},
	{regexp.MustCompile(`(?i)^doctrine\/orm$`), "Doctrine ORM"},
	{regexp.MustCompile(`(?i)^monolog\/monolog$`), "Monolog"},
	{regexp.MustCompile(`(?i)^guzzlehttp\/guzzle$`), "Guzzle"},
	{regexp.MustCompile(`(?i)^predis\/predis$`), "Predis"},
}

var dotnetFrameworks = []framework{
	{regexp.MustCompile(`(?i)^Microsoft\.EntityFrameworkCore(?:\.|$)`), "Entity Framework Core"},
	{regexp.MustCompile(`(?i)^Microsoft\.AspNetCore(?:\.|$)`), "ASP.NET Core"},
	{regexp.MustCompile(`(?i)^Newtonsoft\.Json$`), "Newtonsoft.Json"},
	{regexp.MustCompile(`(?i)^Serilog(?:\.|$)`), "Serilog"},
}
