# help:
# 	@echo "Kegryn deployment commands:"
# 	@echo "  make up       Build and start the stack"
# 	@echo "  make down     Stop the stack"
# 	@echo "  make deploy   Pull and deploy the latest main branch"
# 	@echo "  make logs     Follow service logs"
# 	@echo "  make ps       Show service status"
# 	@echo "  make migrate  Run database migrations"
# 	@echo "  make restart  Restart application services"
# 	@echo "  make generate Regenerate generated code"

# up:

.PHONY: email
email:
	cd clients/packages/email && bun run build
	rm -rf server/internal/platform/email/templates
	mkdir -p server/internal/platform/email/templates
	cp clients/packages/email/out/*.html clients/packages/email/out/*.txt server/internal/platform/email/templates/
