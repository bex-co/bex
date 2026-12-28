# shellcheck shell=sh
# Import each resource: the service and env group by ID, the link by its env group ID
terraform import render_web_service.web srv-placeholder
terraform import render_env_group.group evg-placeholder
terraform import render_env_group_link.link evg-placeholder
