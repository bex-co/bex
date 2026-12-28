import { afterEach, describe, expect, it } from "vitest";
import { loadLanguageResources } from "@/i18n";
import en from "@/i18n/resources-en";
import i18n from "@/i18n/init";
import { translator } from "@/test/translator";
import {
  deployReasonText,
  toDeployReasonTemplate,
} from "@/features/deploys/lib/deploy-reason";
import enDeploys from "@/features/deploys/locales/en";
import deDeploys from "@/features/deploys/locales/de";
import esDeploys from "@/features/deploys/locales/es";
import ptDeploys from "@/features/deploys/locales/pt";
import ruDeploys from "@/features/deploys/locales/ru";
import { extractMessages } from "@/i18n/extract-messages";

type Param = { name: string; value: string };
const wire = (
  code: string,
  params: Param[],
  parts: { code: string; params: Param[]; text: string }[] = [],
  remainder = "",
) => toDeployReasonTemplate({ code, params, parts, remainder });

// w4/566: a reason bex-api names by code reads in the dashboard's language;
// in en exactly as bex-api words it, and an unknown code keeps its sentence.
describe("deployReasonText", () => {
  afterEach(async () => {
    await i18n.changeLanguage("en");
  });
  const detected = wire("http_port_detected", [{ name: "port", value: "80" }]);
  const sentence = "Detected HTTP on port 80; serving it";

  it("reads a known code in en exactly as bex-api's sentence", () => {
    expect(deployReasonText(translator("en"), sentence, detected)).toBe(
      sentence,
    );
  });

  it("words a known code in zh", () => {
    expect(deployReasonText(translator("zh"), sentence, detected)).toBe(
      "已在端口 80 上检测到 HTTP，将通过该端口提供服务",
    );
  });

  // A Chinese page never loads English (w39/m5), so the code is looked up in
  // the page's own catalog.
  it("words a known code in zh with no English catalog loaded", async () => {
    await i18n.changeLanguage("zh");
    i18n.removeResourceBundle("en", "translation");
    try {
      expect(deployReasonText(translator("zh"), sentence, detected)).toBe(
        "已在端口 80 上检测到 HTTP，将通过该端口提供服务",
      );
    } finally {
      i18n.addResourceBundle("en", "translation", en);
    }
  });

  // w4/591: a cancel reason's deploy id reads as-is inside the zh sentence.
  it("words a cancel reason in zh, keeping the deploy id", () => {
    const superseded = wire("superseded_by", [
      { name: "deploy", value: "dep-d4newer" },
    ]);
    expect(
      deployReasonText(
        translator("zh"),
        "Superseded by dep-d4newer",
        superseded,
      ),
    ).toBe("已被 dep-d4newer 取代");
  });

  // w4/630: a startup out-of-memory kill names the compute plan's limit in
  // both languages, with no port hint.
  it("words a startup out-of-memory kill in en and zh", () => {
    const oom = wire("startup_out_of_memory", [
      { name: "memory", value: "512Mi" },
      { name: "code", value: "137" },
    ]);
    const sentence =
      "The instance ran out of memory during startup (512Mi limit on its compute plan; exit code 137) — reduce memory use or choose a larger compute plan";
    expect(deployReasonText(translator("en"), sentence, oom)).toBe(sentence);
    expect(deployReasonText(translator("zh"), sentence, oom)).toBe(
      "实例在启动期间内存不足（其计算套餐的内存上限为 512Mi；退出码 137）— 请减少内存占用或选择更大的计算套餐",
    );
  });

  // A probe stall's {kind} is an English word inside the sentence; the
  // catalog words it too, and en still reads exactly as bex-api's sentence.
  describe("a health-check stall", () => {
    const stallParams = [
      { name: "kind", value: "startup" },
      { name: "path", value: "/healthz" },
      { name: "port", value: "3000" },
      { name: "restarts", value: "3" },
    ];
    const stall = wire("probe_http_failed_restarted", [
      ...stallParams,
      { name: "hint", value: "" },
    ]);
    const sentence =
      "The container is running but its startup health check never succeeded within the rollout window, so the deploy failed: GET /healthz on port 3000." +
      " The liveness check has already restarted the container 3 time(s), so the check is failing rather than merely slow." +
      " Check that the path returns a 2xx or 3xx status on the service's own port.";
    const zhSentence =
      "容器正在运行，但其启动健康检查在发布时限内始终未成功，部署因此失败：端口 3000 上的 GET /healthz。" +
      "存活检查已重启容器 3 次，说明检查确实在失败，而不只是响应慢。" +
      "请确认该路径在服务自身端口上返回 2xx 或 3xx 状态码。";

    it("reads in en exactly as bex-api's sentence", () => {
      expect(deployReasonText(translator("en"), sentence, stall)).toBe(
        sentence,
      );
    });

    it("words the check's kind in zh", () => {
      expect(deployReasonText(translator("zh"), sentence, stall)).toBe(
        zhSentence,
      );
    });

    // w1/171: the stall is a sentence of its own in the deploy page's
    // Notices, the deploys list row and the Events row, so every en form of
    // it opens with a capital, waiting and failed alike; zh keeps its own.
    it("opens a sentence in en for every check, waiting and failed alike", () => {
      const codes = Object.keys(en)
        .filter((key) => key.startsWith("deploys.reason.probe_"))
        .map((key) => key.slice("deploys.reason.".length));
      expect(codes).toEqual(
        expect.arrayContaining(["probe_http_waiting", "probe_http_failed"]),
      );
      for (const code of codes) {
        const template = wire(code, [
          ...stallParams,
          { name: "hint", value: "" },
        ]);
        expect(deployReasonText(translator("en"), "", template)).toMatch(
          /^The container is running but its startup health check /,
        );
        expect(deployReasonText(translator("zh"), "", template)).toMatch(
          /^容器正在运行，但其启动健康检查/,
        );
      }
    });

    // w5/m356: the port hints bex-api read as parts are worded one by one,
    // so the whole stall reads in Chinese; en is still the API's sentence.
    describe("with port hints", () => {
      const noOpen =
        " No open port was detected on the instance: the server must bind host 0.0.0.0 on the port in PORT (10000); it listened on port 3000 before.";
      const worker =
        " If the service does not need to receive traffic on any port, create a background worker instead.";
      const hinted = wire(
        "probe_http_failed_restarted",
        [...stallParams, { name: "hint", value: noOpen + worker }],
        [
          {
            code: "hint_no_open_port_before",
            params: [
              { name: "port", value: "10000" },
              { name: "previous", value: "3000" },
            ],
            text: noOpen,
          },
          { code: "hint_background_worker", params: [], text: worker },
        ],
      );

      it("reads in en exactly as bex-api's sentence", () => {
        expect(
          deployReasonText(
            translator("en"),
            sentence + noOpen + worker,
            hinted,
          ),
        ).toBe(sentence + noOpen + worker);
      });

      it("words every hint in zh", () => {
        expect(
          deployReasonText(
            translator("zh"),
            sentence + noOpen + worker,
            hinted,
          ),
        ).toBe(
          zhSentence +
            "实例上未检测到开放端口：服务器必须绑定到 0.0.0.0，并监听 PORT 环境变量指定的端口（10000）；它之前监听的是端口 3000。" +
            "如果服务不需要在任何端口上接收流量，请改为创建后台工作进程。",
        );
      });

      // w8/388: the scan's localhost and no-HTTP findings name their ports,
      // read the same in en and are worded in zh, as is w8/416's closed PORT.
      it("words the scan's findings in zh", () => {
        const port = { name: "port", value: "10000" };
        const ports = { name: "ports", value: "8080, 10000" };
        const localhost =
          " No open port was detected on 0.0.0.0, but ports are open on localhost (8080, 10000): the server must bind host 0.0.0.0 on the port in PORT (10000).";
        const noHTTP =
          " Ports are open on 0.0.0.0 (8080, 10000) but none answers HTTP: the server must serve HTTP on the port in PORT (10000). If the service does not need to receive public HTTP traffic, create a private service instead.";
        for (const [code, text, zh] of [
          [
            "hint_no_open_port_localhost",
            localhost,
            "在 0.0.0.0 上未检测到开放端口，但 localhost 上有开放端口（8080, 10000）：服务器必须绑定到 0.0.0.0，并监听 PORT 环境变量指定的端口（10000）。",
          ],
          [
            "hint_no_open_http_port",
            noHTTP,
            "0.0.0.0 上有开放端口（8080, 10000），但都不响应 HTTP：服务器必须在 PORT 环境变量指定的端口（10000）上提供 HTTP 服务。如果服务不需要接收公网 HTTP 流量，请改为创建私有服务。",
          ],
          // w8/416: a closed PORT gets Render's fix, bind it or change it.
          [
            "hint_env_port_closed",
            " Nothing accepted a TCP connection on port 10000, set by the service's PORT environment variable. Bind the server to 0.0.0.0 on port 10000, or update the PORT environment variable to the port it listens on.",
            "端口 10000 上没有任何进程接受 TCP 连接，该端口由服务的 PORT 环境变量设定。请让服务器在端口 10000 上绑定 0.0.0.0，或把 PORT 环境变量改为它实际监听的端口。",
          ],
        ]) {
          const found = wire(
            "probe_http_failed_restarted",
            [...stallParams, { name: "hint", value: text }],
            [{ code, params: [port, ports], text }],
          );
          expect(
            deployReasonText(translator("en"), sentence + text, found),
          ).toBe(sentence + text);
          expect(
            deployReasonText(translator("zh"), sentence + text, found),
          ).toBe(zhSentence + zh);
        }
      });

      // w8-routine/431: a web image service's closed primary names the PORT
      // it was given beside the image's declared ports.
      it("words a web image's PORT beside its declared ports in zh", () => {
        const text =
          " Nothing accepted a TCP connection on port 3000, the primary port selected from the image's declared TCP ports (3000). The server must bind host 0.0.0.0 on the port in PORT (10000), or on one of the image's declared ports.";
        const found = wire(
          "probe_http_failed_restarted",
          [...stallParams, { name: "hint", value: text }],
          [
            {
              code: "hint_web_image_declared_ports",
              params: [
                { name: "port", value: "3000" },
                { name: "ports", value: "3000" },
                { name: "env", value: "10000" },
              ],
              text,
            },
          ],
        );
        expect(deployReasonText(translator("en"), sentence + text, found)).toBe(
          sentence + text,
        );
        expect(deployReasonText(translator("zh"), sentence + text, found)).toBe(
          zhSentence +
            "端口 3000 上没有任何进程接受 TCP 连接，它是从镜像声明的 TCP 端口（3000）中选出的主端口。服务器必须绑定到 0.0.0.0，并监听 PORT 环境变量指定的端口（10000）或镜像声明的某个端口。",
        );
      });

      // A hint the dashboard does not word yet reads in bex-api's English,
      // and the tail no template words stays English after the worded ones.
      it("keeps an unworded hint and the remainder in English", () => {
        const unknown = " Something bex words in a newer release.";
        const remainder = " A sentence no template words.";
        const mixed = wire(
          "probe_http_failed_restarted",
          [
            ...stallParams,
            { name: "hint", value: worker + unknown + remainder },
          ],
          [
            { code: "hint_background_worker", params: [], text: worker },
            { code: "hint_from_the_future", params: [], text: unknown },
          ],
          remainder,
        );
        const full = sentence + worker + unknown + remainder;
        expect(deployReasonText(translator("en"), full, mixed)).toBe(full);
        expect(deployReasonText(translator("zh"), full, mixed)).toBe(
          zhSentence +
            "如果服务不需要在任何端口上接收流量，请改为创建后台工作进程。" +
            unknown +
            remainder,
        );
      });
    });

    // A hint no template words at all is the remainder: it stays English
    // after the worded sentence, so the sentence's language never flips.
    it("keeps an unworded hint after the zh sentence", () => {
      const hint = " No open port was detected on the instance.";
      const hinted = wire(
        "probe_http_failed_restarted",
        [...stallParams, { name: "hint", value: hint }],
        [],
        hint,
      );
      expect(deployReasonText(translator("en"), sentence + hint, hinted)).toBe(
        sentence + hint,
      );
      expect(deployReasonText(translator("zh"), sentence + hint, hinted)).toBe(
        zhSentence + hint,
      );
    });
  });

  // w8/384: Render's default check, a connect to any open port, has no path,
  // so neither language tells the user to check one.
  it("words a stall of the any-open-port check without the path advice", () => {
    const worker =
      " If the service does not need to receive traffic on any port, create a background worker instead.";
    const stall = wire(
      "probe_open_port_failed",
      [
        { name: "kind", value: "startup" },
        { name: "hint", value: worker },
      ],
      [{ code: "hint_background_worker", params: [], text: worker }],
    );
    const sentence =
      "The container is running but its startup health check never succeeded within the rollout window, so the deploy failed: a TCP connect to any open port on the instance." +
      " No Health Check Path is set, so the check is a TCP connect, which only asks whether the process is listening on at least one port." +
      worker;
    expect(deployReasonText(translator("en"), sentence, stall)).toBe(sentence);
    const zh = deployReasonText(translator("zh"), sentence, stall);
    expect(zh).toBe(
      "容器正在运行，但其启动健康检查在发布时限内始终未成功，部署因此失败：到实例上任一开放端口的 TCP 连接。" +
        "未设置健康检查路径，因此这项检查只是一次 TCP 连接，只能确认进程是否至少在一个端口上监听。" +
        "如果服务不需要在任何端口上接收流量，请改为创建后台工作进程。",
    );
    expect(zh).not.toContain("路径在服务自身端口上返回");
  });

  // w8/386: a failed deploy's startup crash says its instance stopped, and a
  // clean exit gets Render's early-exit guidance, not the port-bind hint.
  it("words a stopped startup crash by how the process exited", () => {
    const port = [{ name: "port", value: "10000" }];
    const bind =
      " If the crash is a port bind: the process must listen on $PORT (10000).";
    const listen =
      " The server must keep listening on $PORT (10000) until it receives SIGTERM.";
    const crash = wire(
      "startup_crash_stopped",
      [
        { name: "code", value: "1" },
        { name: "hint", value: bind },
      ],
      [{ code: "hint_crash_port_bind", params: port, text: bind }],
    );
    const crashText =
      "Container exited shortly after start and its instance has stopped (last exit code 1) — check the service logs for the crash output." +
      bind;
    expect(deployReasonText(translator("en"), crashText, crash)).toBe(
      crashText,
    );
    expect(deployReasonText(translator("zh"), crashText, crash)).toBe(
      "容器在启动后不久退出，其实例已停止（最后退出码 1）— 请在服务日志中查看崩溃输出。如果崩溃源于端口绑定：进程必须监听 $PORT（10000）。",
    );
    const early = wire(
      "startup_early_exit_stopped",
      [{ name: "hint", value: listen }],
      [{ code: "hint_early_exit_port", params: port, text: listen }],
    );
    const earlyText =
      'Container exited shortly after start and its instance has stopped (last exit code 0): the process exited "successfully" but early.' +
      " A service runs continuously and must not exit until it receives SIGTERM; use a cron job for a task that ends when its work is done." +
      " Check the service logs for why it ended." +
      listen;
    expect(deployReasonText(translator("en"), earlyText, early)).toBe(
      earlyText,
    );
    const zh = deployReasonText(translator("zh"), earlyText, early);
    expect(zh).toContain("其实例已停止");
    expect(zh).toContain("SIGTERM");
    expect(zh).toContain("服务器必须持续监听 $PORT（10000）");
    expect(zh).not.toContain("端口绑定");
  });

  // w3-routine/299: a program the runtime could not start reads as-is inside
  // the page's language, and the shell of a Docker Command keeps its advice.
  it("words a container whose program could not start, keeping the program", () => {
    const program = wire("start_program_missing", [
      { name: "program", value: "/no/such/binary" },
    ]);
    const sentence =
      'Container could not start: the startup program "/no/such/binary" does not exist in this image.' +
      " The program never ran, so there is no application output in the logs. Check the Docker Command and the image's entrypoint.";
    expect(deployReasonText(translator("en"), sentence, program)).toBe(
      sentence,
    );
    expect(deployReasonText(translator("zh"), sentence, program)).toBe(
      "容器无法启动：此镜像中不存在启动程序“/no/such/binary”。该程序从未运行，因此日志中没有应用输出。请检查 Docker 命令和镜像的入口点（entrypoint）。",
    );
    const shell = wire("start_shell_missing", [
      { name: "program", value: "/bin/sh" },
    ]);
    const zh = deployReasonText(translator("zh"), "", shell);
    expect(zh).toContain("Docker 命令通过 /bin/sh -c 运行");
    expect(zh).toContain("或使用包含 /bin/sh 的镜像");
  });

  // w4/m671: a running service's unavailable image starts with its cause, a
  // whole image reason, worded where the sentence places it.
  it("words a running service's unavailable image, cause first", () => {
    const cause =
      "The image ttl.sh/m671:1h was not found in its registry: the repository or tag does not exist. Check the image URL and tag, or deploy a digest that exists";
    const sentence =
      cause +
      ". Running instances are unaffected, but any action that pulls the image again, such as a restart or a scale-up, will fail until the image is reachable again";
    const unavailable = wire(
      "image_unavailable_serving",
      [{ name: "cause", value: cause }],
      [
        {
          code: "image_not_found",
          params: [{ name: "image", value: "ttl.sh/m671:1h" }],
          text: cause,
        },
      ],
    );
    expect(deployReasonText(translator("en"), sentence, unavailable)).toBe(
      sentence,
    );
    expect(deployReasonText(translator("zh"), sentence, unavailable)).toBe(
      "在镜像仓库中找不到镜像 ttl.sh/m671:1h：仓库或标签不存在。请检查镜像 URL 和标签，或部署一个存在的镜像摘要。" +
        "正在运行的实例不受影响，但任何需要重新拉取镜像的操作（例如重启或扩容）都会失败，直到镜像再次可访问",
    );
  });

  // w5/m356: a never-started build's cause is worded too.
  describe("a build that never started", () => {
    const cause =
      "workspace has 2/2 concurrent builds active; waiting for a slot";
    const sentence = "The build never started: " + cause;
    const queued = wire(
      "build_never_started",
      [{ name: "cause", value: cause }],
      [
        {
          code: "queued_build_limit",
          params: [
            { name: "noun", value: "workspace" },
            { name: "active", value: "2" },
            { name: "limit", value: "2" },
          ],
          text: cause,
        },
      ],
    );

    it("reads in en exactly as bex-api's sentence", () => {
      expect(deployReasonText(translator("en"), sentence, queued)).toBe(
        sentence,
      );
    });

    it("words its cause in zh", () => {
      expect(deployReasonText(translator("zh"), sentence, queued)).toBe(
        "构建一直未开始：工作区已有 2/2 个并发构建在运行；正在等待空位",
      );
    });

    // Kubernetes' own words in a capacity wait stay English.
    it("keeps the scheduler's verdict in English", () => {
      const detail = "0/7 nodes are available: 7 Insufficient cpu";
      const capacity = "Waiting for build capacity: " + detail;
      const reason = wire(
        "build_never_started",
        [{ name: "cause", value: capacity }],
        [
          {
            code: "queued_capacity",
            params: [{ name: "detail", value: detail }],
            text: capacity,
          },
        ],
      );
      expect(
        deployReasonText(
          translator("en"),
          "The build never started: " + capacity,
          reason,
        ),
      ).toBe("The build never started: " + capacity);
      expect(
        deployReasonText(
          translator("zh"),
          "The build never started: " + capacity,
          reason,
        ),
      ).toBe("构建一直未开始：正在等待构建资源：" + detail);
    });
  });

  // w5/m356: a deferred restart's wait reads as a duration in zh, and as
  // bex-api's Go duration in en.
  describe("a restart that waited too long", () => {
    it.each([
      ["3h0m0s", "3 小时"],
      ["45m0s", "45 分钟"],
      ["1h30m0s", "1 小时 30 分钟"],
      ["1m30s", "1 分钟 30 秒"],
    ])("words %s", (wait, words) => {
      const sentence = `The deploy this restart waited for did not finish within ${wait}`;
      const reason = wire("restart_wait_timed_out", [
        { name: "wait", value: wait },
      ]);
      expect(deployReasonText(translator("en"), sentence, reason)).toBe(
        sentence,
      );
      expect(deployReasonText(translator("zh"), sentence, reason)).toBe(
        `这次重启等待的部署未在 ${words}内完成`,
      );
    });

    it("keeps a wait in any other shape as-is", () => {
      const reason = wire("restart_wait_timed_out", [
        { name: "wait", value: "500ms" },
      ]);
      expect(deployReasonText(translator("zh"), "", reason)).toBe(
        "这次重启等待的部署未在 500ms内完成",
      );
    });
  });

  it("keeps bex-api's sentence for an unknown code or none", () => {
    const unknown = wire("something_new", []);
    expect(deployReasonText(translator("zh"), "Something new", unknown)).toBe(
      "Something new",
    );
    expect(deployReasonText(translator("zh"), "Plain text", null)).toBe(
      "Plain text",
    );
  });
});

// zh fills the same parameters as en for every template, so no value drops.
it("words every deploy reason in zh with en's parameters", async () => {
  const zh = await loadLanguageResources("zh");
  const params = (message: string) =>
    [...message.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort();
  const keys = Object.keys(en).filter((k) => k.startsWith("deploys.reason."));
  expect(keys.length).toBeGreaterThan(0);
  for (const key of keys) {
    expect(zh[key], key).toBeDefined();
    expect(params(zh[key]), key).toEqual(params(en[key]));
  }
});

// w3-routine/245: every reason is a sentence of its own in the deploy page's
// Notices, the deploys list row and the Events row, so it opens with a
// capital in every language that has case, as w1/171 made the health-check
// stall do: a crash, a missing image, a pre-deploy failure, a timed-out build
// and a queued build alike. Only the five reasons that open with a value or
// the brand do not, and a hint continues the sentence before it.
describe("the deploy reason catalogs", () => {
  const opensWithAValue = [
    "image_credential_refused",
    "image_source_credential_refused",
    "image_unavailable_serving",
    "queued_build_limit",
    "platform_error",
  ];
  const cased = {
    en: extractMessages(enDeploys),
    de: deDeploys,
    es: esDeploys,
    pt: ptDeploys,
    ru: ruDeploys,
  };

  it.each(Object.entries(cased))(
    "open every reason with a capital in %s",
    (_, catalog) => {
      const reasons = Object.entries(catalog).filter(
        ([key]) =>
          key.startsWith("deploys.reason.") &&
          !key.startsWith("deploys.reason.hint_"),
      );
      expect(reasons.map(([key]) => key)).toEqual(
        expect.arrayContaining([
          "deploys.reason.startup_crash_stopped",
          "deploys.reason.queued_capacity",
        ]),
      );
      for (const [key, message] of reasons) {
        const code = key.slice("deploys.reason.".length);
        if (opensWithAValue.includes(code) && /^(\{|bex )/.test(message)) {
          continue;
        }
        expect(`${code}: ${message}`).toMatch(/^[a-z_]+: \p{Lu}/u);
      }
    },
  );
});
