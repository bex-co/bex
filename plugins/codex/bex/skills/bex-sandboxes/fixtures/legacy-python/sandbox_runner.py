import asyncio
import os
from datetime import datetime, timedelta, timezone
from render import RenderAsync
from render.experimental.sandbox import SandboxExecOutput


async def build_and_run(group_id: str) -> None:
    sandboxes = RenderAsync(base_url="https://api.bex.co", token=os.environ["BEX_API_KEY"]).sandboxes

    build = await sandboxes.builds.create(
        sandbox_group_id=group_id,
        name="agent-base",
        source="python:3.13",
    )

    sandbox = await sandboxes.create(
        sandbox_group_id=group_id,
        build_id=build.id,
        timeout_seconds=600,
        env={"OPENAI_API_KEY": os.environ["OPENAI_API_KEY"]},
    )

    async for event in sandboxes.exec(sandbox.id, "python --version"):
        if isinstance(event, SandboxExecOutput):
            print(event.data, end="")

    await sandboxes.snapshots.create(
        sandbox.id,
        kind="filesystem",
        name="agent-base-snap",
        expires_at=datetime.now(timezone.utc) + timedelta(days=365),
    )
    await sandboxes.terminate(sandbox.id)


if __name__ == "__main__":
    asyncio.run(build_and_run(os.environ["SANDBOX_GROUP_ID"]))
