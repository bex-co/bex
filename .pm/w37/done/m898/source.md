# 105 — Total Requests' legend and bars filter by their status code or host, as Render's do

Why: on Render's service Metrics page, clicking a status code's or a host's legend entry or bar under Total Requests picks it in the Status Code or Host filter, and the legend fades every other entry while the tooltip is on one. bex's legend and bars do neither.

- **Render** (its public dashboard bundle, no sign-in, 2026-12-09; `src-vtWWHPG5.js`, `ServiceMetrics-Zs_jeyzi.js`; recorded in [metrics-page.md § Legend order, overflow and names](../../../../docs/render-artifacts/metrics-page.md#legend-order-overflow-and-names-w2103-2026-12-09)):
  - The bar chart `ri` and its legend `qr` call `onSeriesClick` with the series' key: a click on a legend entry, or on the chart while its tooltip is on a series. With `onSeriesClick` set, the tooltip ends with "Click to filter", and each legend entry has `cursor-pointer`.
  - The service page's `onSeriesClick` picks the clicked status code in the Status Code filter when Total Requests is grouped by status code, and the clicked host in the Host filter when grouped by host (`w({label, selected: true})`, `T({label, selected: true})`). Ungrouped, it does nothing.
  - While the tooltip is on a series, `qr` gives every other legend entry `text-faint`.
- **bex:** `ChartLegend` (`dashboard/src/features/metrics/components/svg-line-chart.tsx`) draws plain entries. `SvgBarChart` (`svg-bar-chart.tsx`) shows one tooltip per bar, for every segment at once, so no segment is the one under the pointer. `NetworkMetricsCard` (`network-metrics-card.tsx`) owns the Status Code and Host filters but passes the chart no click handler.
- **Done when:** on a service's Total Requests grouped by status code or host, clicking a legend entry or a bar segment, or pressing Enter on one, adds that code or host to its filter. The tooltip names the segment under the pointer and says "Click to filter". The legend fades the other entries while the tooltip is on a segment. Ungrouped Total Requests and the other bar charts do not filter. This holds in eight locales, and tests pin it.
- **Render parity:** applies (dashboard UI).
