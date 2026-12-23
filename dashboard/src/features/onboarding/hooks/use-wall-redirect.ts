// Copyright 2026 Tian Pan
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import { useEffect } from "react";
import { useNavigate } from "@tanstack/react-router";
import { currentHref } from "@/common/lib/safe-next";

/** Sends a blocked person to a sign-up wall, `wallPath` of the page they are on
 *  (the guarded `next` that wall continues to). */
export function useWallRedirect(
  blocked: boolean,
  wallPath: (next: string) => string,
): void {
  const navigate = useNavigate();
  useEffect(() => {
    if (!blocked) return;
    void navigate({ to: "/", href: wallPath(currentHref()), replace: true });
  }, [blocked, wallPath, navigate]);
}
