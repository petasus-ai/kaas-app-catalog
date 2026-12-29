-- The quantile of a histogram, as Prometheus reckons it: SigNoz's queries call it. SigNoz has a program of
-- its own for it, which its chart takes from GitHub; this is the same in SQL.
--   buckets: the upper bounds, the last one infinite. counts: how many are at most that, for each bound.
-- An arrayMap over an array of one is a name for a value: SQL functions of ClickHouse have no other.
CREATE OR REPLACE FUNCTION histogramQuantile ON CLUSTER `__CLUSTER__` AS (hq_buckets, hq_counts, hq_quantile) ->
arrayElement(arrayMap((hq_b, hq_c, hq_q) ->
  -- The bounds in order, each once.
  arrayElement(arrayMap(hq_u ->
    -- The counts of these bounds, which may not fall.
    arrayElement(arrayMap(hq_m ->
      multiIf(
        isNaN(hq_q), nan,
        hq_q < 0, -inf,
        hq_q > 1, inf,
        length(hq_u) < 2 OR NOT (hq_u[-1] = inf) OR NOT (hq_m[-1] > 0), nan,
        -- The first bucket that holds the rank, and the place in it.
        arrayElement(arrayMap(hq_i ->
          multiIf(
            hq_i >= length(hq_u), hq_u[-2],
            hq_i = 1 AND hq_u[1] <= 0, hq_u[1],
            hq_i = 1, hq_u[1] * (hq_q * hq_m[-1]) / hq_m[1],
            hq_u[hq_i - 1] + (hq_u[hq_i] - hq_u[hq_i - 1])
              * (hq_q * hq_m[-1] - hq_m[hq_i - 1]) / (hq_m[hq_i] - hq_m[hq_i - 1])),
          [toInt64(arrayFirstIndex(hq_x -> hq_x >= hq_q * hq_m[-1], hq_m))]), 1)),
      [arrayMap(hq_n -> arrayMax(arrayMap(hq_l -> arraySum((hq_y, hq_z) -> if(hq_y = hq_l, hq_z, 0), hq_b, hq_c),
        arraySlice(hq_u, 1, hq_n))), arrayEnumerate(hq_u))]), 1),
    [arraySort(arrayDistinct(hq_b))]), 1),
  [arrayMap(hq_v -> toFloat64(hq_v), hq_buckets)], [arrayMap(hq_v -> toFloat64(hq_v), hq_counts)], [toFloat64(hq_quantile)]), 1);
