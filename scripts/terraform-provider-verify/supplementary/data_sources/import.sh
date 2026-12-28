# shellcheck shell=sh
# Import each resource by its ID
terraform import render_project.project prj-placeholder
terraform import render_background_worker.worker srv-placeholder
terraform import render_cron_job.cron crn-placeholder
terraform import render_private_service.private srv-placeholder
# render_webhook implements no import at the pin (Resource Import Not Implemented).
