# Optimisation Research Lab: results (slices A and B)

Algorithms: shipped greedy, deadline-aware greedy (`greedy_edf`), random search, GA, PSO, GWO (original Grey Wolf Optimizer only). Produced by
`go run ./cmd/optlab -instances 20 -repeats 3 -evals 4000` (default weights, four workloads) and the same command with `-weights coverage_first|deadline_first|equal -workloads medium,overloaded`. Synthetic instances 1..20, 3 repeats, 4000 evaluations per run, equal budget for every search algorithm. Re-running prints the same numbers except run times. Read `docs/optimisation-lab.md` first: the objective, its weights and the instances are all ours, so everything below is conditional on them.

## What the numbers support

- **Feasibility:** every schedule from every algorithm in every run passed the independent hard-constraint validator (100%). The decoder guarantees this by construction; the figure confirms decoder and validator agree and does not separate the algorithms.
- **GA and GWO are not distinguishable in any consistent direction.** GA minus GWO, paired by instance: light +0.015 (CI +0.011 to +0.019, GA better on 18 of 20), medium +0.009 (+0.004 to +0.014, 15 of 20), heavy -0.002 (-0.006 to +0.002, 6 of 20), overloaded -0.001 (-0.005 to +0.004, 10 of 20). The differences are at most 0.015 of an objective that spans 0 to 1. GA is slightly ahead on light and medium; on heavy and overloaded workloads they tie.
- **PSO was the weakest of the three metaheuristics in this setup:** below GA by 0.012 to 0.035 and below GWO by up to 0.036 (except on the light workload, where GWO and PSO tie: -0.003, CI -0.009 to +0.003), with the largest run-to-run variation (stability SD 0.011 to 0.017 against 0.006 to 0.011 for the GA). With default constants, a 30-particle swarm and no tuning, it also did not clearly beat the deadline-aware greedy on the overloaded workload (-0.004, CI -0.016 to +0.008, better on 11 of 20). This says something about *these defaults on this encoding*, not about PSO in general.
- **All three metaheuristics beat random search at equal budget on every workload** (e.g. GA +0.051 to +0.108), so the search is doing real work, and all beat the shipped scheduler (e.g. GA +0.144 to +0.199).
- **Most of the gain over the shipped scheduler comes from using deadlines, not from search.** The deadline-aware greedy alone gains +0.082 (light) to +0.112 (overloaded) over the shipped scheduler, and random search loses to it on medium, heavy and overloaded workloads. The GA and GWO add +0.03 to +0.12 on top, with the margin shrinking as the workload grows.
- **When deadlines dominate the objective and the load is heavy, search adds almost nothing.** With `deadline_first` weights on the overloaded workload, GA beat the deadline-aware greedy by +0.012 (CI +0.000 to +0.023, 12 of 20), GWO by +0.011 (CI -0.002 to +0.025, 11 of 20) and PSO lost to it by -0.044 (it won only 1 of 20). Here a one-line rule matches the metaheuristics, at 0.1 ms against about 120 ms.
- **Search wins most when many soft goals compete** (`equal` weights, overloaded): GA beat the deadline-aware greedy by +0.149, GWO by +0.143, PSO by +0.106.
- **The ordering GA ≈ GWO > PSO and "all searches beat random and the shipped greedy" held under all four weight presets** on the medium and overloaded workloads. The size of the margins over the deadline-aware greedy did change with the weights (from +0.012 to +0.149), so absolute conclusions are weight-dependent.
- **Components are not uniformly better.** On heavy and overloaded workloads the shipped greedy places more priority-weighted work than the metaheuristics (overloaded coverage 0.725 against 0.657 GA, 0.660 GWO) and leaves fewer tasks unscheduled (10.4 against 12.05 GA); even under `coverage_first` weights it kept the highest coverage (0.725) while the GA and GWO still won the combined objective. On light workloads the shipped greedy has the best balance (0.857 against 0.769 GA).
- **Run time:** greedy and the deadline-aware greedy about 0.1 ms; search algorithms about 70 to 135 ms for 4000 evaluations, increasing with the workload.

## What they do not support

- No claim that any algorithm is better for real students: instances are synthetic, the objective weights are our judgement (the presets only show how far the conclusions move), and nothing measures learning.
- No tuning of any algorithm was done, so rankings among the metaheuristics reflect their default settings. A fair tuning study (same tuning budget for each) is not done; PSO in particular might close the gap.
- No claim about Modified GWO: not implemented because its formulation could not be verified.
- 20 instances per cell with 3 repeats: differences below about 0.01 are within what these samples can resolve.

## Full output: default weights

### Optimisation Research Lab: experiment report

Generated problems (synthetic weeks, see `generate.go`), not real students. Instances 1..20 per workload, 3 repeats per instance with different algorithm seeds, 4000 objective evaluations per run, Go go1.27.1.

Objective weights (default): {Coverage:0.35 Deadline:0.25 Balance:0.15 Switching:0.1 Preference:0.1 Revision:0.05}. Mean, SD and 95% t-interval over runs. Feasible % is the share of runs whose schedule passed the independent hard-constraint validator.

#### light workload

| Algorithm | Feasible % | Objective (mean, SD) | 95% CI | Coverage | Deadline | Balance | Switching | Preference | Revision | Unscheduled tasks | Runtime ms | Stability SD |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| greedy | 100 | 0.750, 0.062 | 0.720 to 0.779 | 1.000 | 0.725 | 0.857 | 0.262 | 0.332 | 0.608 | 0.00 | 0.0 | 0.0000 |
| greedy_edf | 100 | 0.832, 0.018 | 0.824 to 0.841 | 1.000 | 1.000 | 0.498 | 0.457 | 0.618 | 1.000 | 0.00 | 0.0 | 0.0000 |
| random | 100 | 0.898, 0.019 | 0.893 to 0.902 | 1.000 | 0.991 | 0.701 | 0.674 | 0.820 | 0.904 | 0.00 | 38.2 | 0.0067 |
| ga | 100 | 0.949, 0.010 | 0.946 to 0.951 | 1.000 | 0.999 | 0.769 | 0.958 | 0.886 | 0.984 | 0.00 | 42.7 | 0.0059 |
| pso | 100 | 0.937, 0.019 | 0.932 to 0.942 | 1.000 | 0.990 | 0.776 | 0.902 | 0.868 | 0.929 | 0.00 | 40.3 | 0.0108 |
| gwo | 100 | 0.934, 0.015 | 0.930 to 0.938 | 1.000 | 1.000 | 0.701 | 0.934 | 0.861 | 0.990 | 0.00 | 44.2 | 0.0098 |

Paired comparisons on the same instances (objective difference, first minus second; the second is a baseline or another search algorithm):

| First | Second | Mean difference | 95% CI | Better | Worse | Equal |
| --- | --- | --- | --- | --- | --- | --- |
| ga | greedy | +0.199 | +0.170 to +0.228 | 20 | 0 | 0 |
| ga | greedy_edf | +0.117 | +0.109 to +0.124 | 20 | 0 | 0 |
| ga | gwo | +0.015 | +0.011 to +0.019 | 18 | 2 | 0 |
| ga | pso | +0.012 | +0.005 to +0.018 | 16 | 4 | 0 |
| ga | random | +0.051 | +0.044 to +0.058 | 20 | 0 | 0 |
| gwo | greedy | +0.184 | +0.154 to +0.215 | 20 | 0 | 0 |
| gwo | greedy_edf | +0.102 | +0.094 to +0.110 | 20 | 0 | 0 |
| gwo | pso | -0.003 | -0.009 to +0.003 | 7 | 13 | 0 |
| gwo | random | +0.037 | +0.029 to +0.044 | 20 | 0 | 0 |
| pso | greedy | +0.188 | +0.159 to +0.216 | 20 | 0 | 0 |
| pso | greedy_edf | +0.105 | +0.096 to +0.115 | 20 | 0 | 0 |
| pso | random | +0.040 | +0.032 to +0.048 | 20 | 0 | 0 |
| random | greedy | +0.148 | +0.122 to +0.174 | 20 | 0 | 0 |
| random | greedy_edf | +0.065 | +0.058 to +0.073 | 20 | 0 | 0 |

Convergence (mean best objective at 5%, 25%, 50%, 100% of the budget):

- random: 0.868, 0.889, 0.892, 0.898
- ga: 0.897, 0.943, 0.948, 0.949
- pso: 0.896, 0.931, 0.935, 0.937
- gwo: 0.897, 0.921, 0.931, 0.934

#### medium workload

| Algorithm | Feasible % | Objective (mean, SD) | 95% CI | Coverage | Deadline | Balance | Switching | Preference | Revision | Unscheduled tasks | Runtime ms | Stability SD |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| greedy | 100 | 0.759, 0.032 | 0.744 to 0.774 | 1.000 | 0.724 | 0.899 | 0.293 | 0.414 | 0.457 | 0.00 | 0.0 | 0.0000 |
| greedy_edf | 100 | 0.868, 0.012 | 0.862 to 0.873 | 1.000 | 1.000 | 0.777 | 0.485 | 0.530 | 0.991 | 0.00 | 0.1 | 0.0000 |
| random | 100 | 0.848, 0.018 | 0.843 to 0.853 | 0.999 | 0.947 | 0.837 | 0.438 | 0.519 | 0.801 | 0.02 | 72.0 | 0.0075 |
| ga | 100 | 0.914, 0.013 | 0.910 to 0.917 | 1.000 | 0.997 | 0.901 | 0.778 | 0.537 | 0.960 | 0.00 | 79.9 | 0.0058 |
| pso | 100 | 0.887, 0.017 | 0.883 to 0.891 | 1.000 | 0.958 | 0.882 | 0.693 | 0.529 | 0.862 | 0.00 | 105.1 | 0.0135 |
| gwo | 100 | 0.905, 0.010 | 0.903 to 0.908 | 1.000 | 1.000 | 0.834 | 0.779 | 0.536 | 0.969 | 0.00 | 127.6 | 0.0074 |

Paired comparisons on the same instances (objective difference, first minus second; the second is a baseline or another search algorithm):

| First | Second | Mean difference | 95% CI | Better | Worse | Equal |
| --- | --- | --- | --- | --- | --- | --- |
| ga | greedy | +0.155 | +0.139 to +0.170 | 20 | 0 | 0 |
| ga | greedy_edf | +0.046 | +0.039 to +0.053 | 20 | 0 | 0 |
| ga | gwo | +0.009 | +0.004 to +0.014 | 15 | 5 | 0 |
| ga | pso | +0.027 | +0.022 to +0.032 | 20 | 0 | 0 |
| ga | random | +0.066 | +0.060 to +0.072 | 20 | 0 | 0 |
| gwo | greedy | +0.146 | +0.131 to +0.161 | 20 | 0 | 0 |
| gwo | greedy_edf | +0.037 | +0.031 to +0.044 | 20 | 0 | 0 |
| gwo | pso | +0.018 | +0.014 to +0.023 | 19 | 1 | 0 |
| gwo | random | +0.057 | +0.051 to +0.064 | 20 | 0 | 0 |
| pso | greedy | +0.128 | +0.114 to +0.141 | 20 | 0 | 0 |
| pso | greedy_edf | +0.019 | +0.012 to +0.026 | 17 | 3 | 0 |
| pso | random | +0.039 | +0.034 to +0.044 | 20 | 0 | 0 |
| random | greedy | +0.089 | +0.075 to +0.102 | 20 | 0 | 0 |
| random | greedy_edf | -0.020 | -0.029 to -0.010 | 4 | 16 | 0 |

Convergence (mean best objective at 5%, 25%, 50%, 100% of the budget):

- random: 0.822, 0.838, 0.843, 0.848
- ga: 0.850, 0.896, 0.909, 0.914
- pso: 0.838, 0.873, 0.882, 0.887
- gwo: 0.855, 0.885, 0.896, 0.905

#### heavy workload

| Algorithm | Feasible % | Objective (mean, SD) | 95% CI | Coverage | Deadline | Balance | Switching | Preference | Revision | Unscheduled tasks | Runtime ms | Stability SD |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| greedy | 100 | 0.685, 0.044 | 0.664 to 0.705 | 0.924 | 0.645 | 0.872 | 0.242 | 0.369 | 0.157 | 3.20 | 0.1 | 0.0000 |
| greedy_edf | 100 | 0.788, 0.023 | 0.777 to 0.799 | 0.888 | 1.000 | 0.877 | 0.445 | 0.446 | 0.128 | 4.50 | 0.1 | 0.0000 |
| random | 100 | 0.758, 0.035 | 0.749 to 0.767 | 0.853 | 0.857 | 0.874 | 0.383 | 0.443 | 0.626 | 4.75 | 146.2 | 0.0078 |
| ga | 100 | 0.843, 0.027 | 0.836 to 0.851 | 0.882 | 0.970 | 0.884 | 0.703 | 0.444 | 0.895 | 4.10 | 167.1 | 0.0072 |
| pso | 100 | 0.819, 0.030 | 0.812 to 0.827 | 0.875 | 0.940 | 0.881 | 0.619 | 0.443 | 0.798 | 4.38 | 172.1 | 0.0147 |
| gwo | 100 | 0.845, 0.028 | 0.838 to 0.853 | 0.887 | 0.969 | 0.886 | 0.683 | 0.444 | 0.949 | 4.02 | 177.4 | 0.0083 |

Paired comparisons on the same instances (objective difference, first minus second; the second is a baseline or another search algorithm):

| First | Second | Mean difference | 95% CI | Better | Worse | Equal |
| --- | --- | --- | --- | --- | --- | --- |
| ga | greedy | +0.159 | +0.141 to +0.176 | 20 | 0 | 0 |
| ga | greedy_edf | +0.055 | +0.051 to +0.060 | 20 | 0 | 0 |
| ga | gwo | -0.002 | -0.006 to +0.002 | 6 | 14 | 0 |
| ga | pso | +0.024 | +0.018 to +0.030 | 20 | 0 | 0 |
| ga | random | +0.085 | +0.077 to +0.094 | 20 | 0 | 0 |
| gwo | greedy | +0.161 | +0.144 to +0.177 | 20 | 0 | 0 |
| gwo | greedy_edf | +0.057 | +0.052 to +0.063 | 20 | 0 | 0 |
| gwo | pso | +0.026 | +0.020 to +0.032 | 20 | 0 | 0 |
| gwo | random | +0.087 | +0.078 to +0.096 | 20 | 0 | 0 |
| pso | greedy | +0.135 | +0.118 to +0.151 | 20 | 0 | 0 |
| pso | greedy_edf | +0.031 | +0.024 to +0.039 | 19 | 1 | 0 |
| pso | random | +0.061 | +0.055 to +0.068 | 20 | 0 | 0 |
| random | greedy | +0.073 | +0.057 to +0.090 | 20 | 0 | 0 |
| random | greedy_edf | -0.030 | -0.041 to -0.019 | 3 | 17 | 0 |

Convergence (mean best objective at 5%, 25%, 50%, 100% of the budget):

- random: 0.734, 0.749, 0.755, 0.758
- ga: 0.756, 0.817, 0.835, 0.843
- pso: 0.750, 0.789, 0.808, 0.819
- gwo: 0.765, 0.811, 0.831, 0.845

#### overloaded workload

| Algorithm | Feasible % | Objective (mean, SD) | 95% CI | Coverage | Deadline | Balance | Switching | Preference | Revision | Unscheduled tasks | Runtime ms | Stability SD |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| greedy | 100 | 0.579, 0.052 | 0.554 to 0.603 | 0.725 | 0.494 | 0.875 | 0.268 | 0.372 | 0.120 | 10.40 | 0.1 | 0.0000 |
| greedy_edf | 100 | 0.691, 0.041 | 0.672 to 0.711 | 0.648 | 0.950 | 0.877 | 0.479 | 0.447 | 0.057 | 11.80 | 0.1 | 0.0000 |
| random | 100 | 0.614, 0.033 | 0.606 to 0.623 | 0.626 | 0.635 | 0.879 | 0.386 | 0.439 | 0.439 | 13.88 | 171.8 | 0.0081 |
| ga | 100 | 0.722, 0.038 | 0.712 to 0.732 | 0.657 | 0.836 | 0.883 | 0.707 | 0.442 | 0.719 | 12.05 | 191.9 | 0.0111 |
| pso | 100 | 0.687, 0.038 | 0.678 to 0.697 | 0.646 | 0.758 | 0.883 | 0.643 | 0.440 | 0.621 | 13.30 | 191.7 | 0.0171 |
| gwo | 100 | 0.723, 0.032 | 0.715 to 0.731 | 0.660 | 0.829 | 0.884 | 0.688 | 0.441 | 0.783 | 12.25 | 205.9 | 0.0095 |

Paired comparisons on the same instances (objective difference, first minus second; the second is a baseline or another search algorithm):

| First | Second | Mean difference | 95% CI | Better | Worse | Equal |
| --- | --- | --- | --- | --- | --- | --- |
| ga | greedy | +0.144 | +0.128 to +0.160 | 20 | 0 | 0 |
| ga | greedy_edf | +0.031 | +0.020 to +0.042 | 19 | 1 | 0 |
| ga | gwo | -0.001 | -0.005 to +0.004 | 10 | 10 | 0 |
| ga | pso | +0.035 | +0.026 to +0.044 | 20 | 0 | 0 |
| ga | random | +0.108 | +0.102 to +0.115 | 20 | 0 | 0 |
| gwo | greedy | +0.144 | +0.130 to +0.159 | 20 | 0 | 0 |
| gwo | greedy_edf | +0.032 | +0.022 to +0.041 | 20 | 0 | 0 |
| gwo | pso | +0.036 | +0.028 to +0.043 | 20 | 0 | 0 |
| gwo | random | +0.109 | +0.103 to +0.114 | 20 | 0 | 0 |
| pso | greedy | +0.109 | +0.092 to +0.126 | 20 | 0 | 0 |
| pso | greedy_edf | -0.004 | -0.016 to +0.008 | 11 | 9 | 0 |
| pso | random | +0.073 | +0.067 to +0.080 | 20 | 0 | 0 |
| random | greedy | +0.036 | +0.021 to +0.050 | 16 | 4 | 0 |
| random | greedy_edf | -0.077 | -0.089 to -0.065 | 0 | 20 | 0 |

Convergence (mean best objective at 5%, 25%, 50%, 100% of the budget):

- random: 0.590, 0.602, 0.609, 0.614
- ga: 0.613, 0.683, 0.710, 0.722
- pso: 0.612, 0.654, 0.674, 0.687
- gwo: 0.623, 0.679, 0.706, 0.723


## Full output: coverage_first weights (medium and overloaded)



Generated problems (synthetic weeks, see `generate.go`), not real students. Instances 1..20 per workload, 3 repeats per instance with different algorithm seeds, 4000 objective evaluations per run, Go go1.27.1.

Objective weights (coverage_first): {Coverage:0.6 Deadline:0.15 Balance:0.1 Switching:0.05 Preference:0.05 Revision:0.05}. Mean, SD and 95% t-interval over runs. Feasible % is the share of runs whose schedule passed the independent hard-constraint validator.

#### medium workload

| Algorithm | Feasible % | Objective (mean, SD) | 95% CI | Coverage | Deadline | Balance | Switching | Preference | Revision | Unscheduled tasks | Runtime ms | Stability SD |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| greedy | 100 | 0.857, 0.024 | 0.846 to 0.868 | 1.000 | 0.724 | 0.899 | 0.293 | 0.414 | 0.457 | 0.00 | 0.1 | 0.0000 |
| greedy_edf | 100 | 0.928, 0.007 | 0.925 to 0.931 | 1.000 | 1.000 | 0.777 | 0.485 | 0.530 | 0.991 | 0.00 | 0.1 | 0.0000 |
| random | 100 | 0.915, 0.012 | 0.911 to 0.918 | 1.000 | 0.939 | 0.836 | 0.407 | 0.514 | 0.881 | 0.00 | 112.4 | 0.0053 |
| ga | 100 | 0.954, 0.008 | 0.952 to 0.956 | 1.000 | 0.994 | 0.908 | 0.760 | 0.537 | 0.979 | 0.00 | 125.3 | 0.0042 |
| pso | 100 | 0.939, 0.010 | 0.937 to 0.942 | 1.000 | 0.960 | 0.886 | 0.686 | 0.531 | 0.918 | 0.00 | 115.9 | 0.0065 |
| gwo | 100 | 0.947, 0.005 | 0.946 to 0.948 | 1.000 | 1.000 | 0.841 | 0.742 | 0.533 | 0.981 | 0.00 | 131.0 | 0.0030 |

Paired comparisons on the same instances (objective difference, first minus second; the second is a baseline or another search algorithm):

| First | Second | Mean difference | 95% CI | Better | Worse | Equal |
| --- | --- | --- | --- | --- | --- | --- |
| ga | greedy | +0.097 | +0.085 to +0.109 | 20 | 0 | 0 |
| ga | greedy_edf | +0.026 | +0.021 to +0.030 | 20 | 0 | 0 |
| ga | gwo | +0.007 | +0.004 to +0.010 | 15 | 5 | 0 |
| ga | pso | +0.014 | +0.011 to +0.018 | 20 | 0 | 0 |
| ga | random | +0.039 | +0.035 to +0.044 | 20 | 0 | 0 |
| gwo | greedy | +0.090 | +0.079 to +0.101 | 20 | 0 | 0 |
| gwo | greedy_edf | +0.019 | +0.015 to +0.022 | 20 | 0 | 0 |
| gwo | pso | +0.007 | +0.004 to +0.011 | 17 | 3 | 0 |
| gwo | random | +0.032 | +0.027 to +0.037 | 20 | 0 | 0 |
| pso | greedy | +0.083 | +0.072 to +0.093 | 20 | 0 | 0 |
| pso | greedy_edf | +0.011 | +0.007 to +0.016 | 18 | 2 | 0 |
| pso | random | +0.025 | +0.022 to +0.028 | 20 | 0 | 0 |
| random | greedy | +0.058 | +0.048 to +0.068 | 20 | 0 | 0 |
| random | greedy_edf | -0.013 | -0.020 to -0.007 | 5 | 15 | 0 |

Convergence (mean best objective at 5%, 25%, 50%, 100% of the budget):

- random: 0.897, 0.908, 0.911, 0.915
- ga: 0.914, 0.944, 0.952, 0.954
- pso: 0.910, 0.930, 0.937, 0.939
- gwo: 0.916, 0.937, 0.942, 0.947

#### overloaded workload

| Algorithm | Feasible % | Objective (mean, SD) | 95% CI | Coverage | Deadline | Balance | Switching | Preference | Revision | Unscheduled tasks | Runtime ms | Stability SD |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| greedy | 100 | 0.635, 0.040 | 0.616 to 0.653 | 0.725 | 0.494 | 0.875 | 0.268 | 0.372 | 0.120 | 10.40 | 0.0 | 0.0000 |
| greedy_edf | 100 | 0.668, 0.043 | 0.648 to 0.688 | 0.648 | 0.950 | 0.877 | 0.479 | 0.447 | 0.057 | 11.80 | 0.1 | 0.0000 |
| random | 100 | 0.626, 0.030 | 0.619 to 0.634 | 0.640 | 0.593 | 0.878 | 0.352 | 0.438 | 0.523 | 13.95 | 174.3 | 0.0058 |
| ga | 100 | 0.714, 0.035 | 0.705 to 0.723 | 0.695 | 0.777 | 0.884 | 0.664 | 0.440 | 0.749 | 11.65 | 187.9 | 0.0081 |
| pso | 100 | 0.685, 0.032 | 0.676 to 0.693 | 0.673 | 0.721 | 0.884 | 0.574 | 0.438 | 0.676 | 12.70 | 188.1 | 0.0119 |
| gwo | 100 | 0.715, 0.033 | 0.707 to 0.724 | 0.694 | 0.778 | 0.886 | 0.642 | 0.440 | 0.793 | 11.38 | 204.8 | 0.0083 |

Paired comparisons on the same instances (objective difference, first minus second; the second is a baseline or another search algorithm):

| First | Second | Mean difference | 95% CI | Better | Worse | Equal |
| --- | --- | --- | --- | --- | --- | --- |
| ga | greedy | +0.080 | +0.068 to +0.091 | 20 | 0 | 0 |
| ga | greedy_edf | +0.046 | +0.034 to +0.058 | 20 | 0 | 0 |
| ga | gwo | -0.001 | -0.005 to +0.003 | 8 | 12 | 0 |
| ga | pso | +0.030 | +0.023 to +0.036 | 20 | 0 | 0 |
| ga | random | +0.088 | +0.083 to +0.093 | 20 | 0 | 0 |
| gwo | greedy | +0.081 | +0.071 to +0.091 | 20 | 0 | 0 |
| gwo | greedy_edf | +0.047 | +0.036 to +0.058 | 20 | 0 | 0 |
| gwo | pso | +0.031 | +0.025 to +0.037 | 20 | 0 | 0 |
| gwo | random | +0.089 | +0.084 to +0.094 | 20 | 0 | 0 |
| pso | greedy | +0.050 | +0.041 to +0.060 | 20 | 0 | 0 |
| pso | greedy_edf | +0.017 | +0.007 to +0.027 | 17 | 3 | 0 |
| pso | random | +0.058 | +0.053 to +0.063 | 20 | 0 | 0 |
| random | greedy | -0.008 | -0.018 to +0.002 | 9 | 11 | 0 |
| random | greedy_edf | -0.042 | -0.053 to -0.030 | 2 | 18 | 0 |

Convergence (mean best objective at 5%, 25%, 50%, 100% of the budget):

- random: 0.609, 0.618, 0.624, 0.626
- ga: 0.629, 0.689, 0.706, 0.714
- pso: 0.630, 0.664, 0.675, 0.685
- gwo: 0.636, 0.685, 0.705, 0.715


## Full output: deadline_first weights (medium and overloaded)



Generated problems (synthetic weeks, see `generate.go`), not real students. Instances 1..20 per workload, 3 repeats per instance with different algorithm seeds, 4000 objective evaluations per run, Go go1.27.1.

Objective weights (deadline_first): {Coverage:0.2 Deadline:0.5 Balance:0.1 Switching:0.05 Preference:0.1 Revision:0.05}. Mean, SD and 95% t-interval over runs. Feasible % is the share of runs whose schedule passed the independent hard-constraint validator.

#### medium workload

| Algorithm | Feasible % | Objective (mean, SD) | 95% CI | Coverage | Deadline | Balance | Switching | Preference | Revision | Unscheduled tasks | Runtime ms | Stability SD |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| greedy | 100 | 0.731, 0.066 | 0.700 to 0.762 | 1.000 | 0.724 | 0.899 | 0.293 | 0.414 | 0.457 | 0.00 | 0.1 | 0.0000 |
| greedy_edf | 100 | 0.905, 0.006 | 0.902 to 0.908 | 1.000 | 1.000 | 0.777 | 0.485 | 0.530 | 0.991 | 0.00 | 0.1 | 0.0000 |
| random | 100 | 0.877, 0.023 | 0.871 to 0.883 | 0.999 | 0.970 | 0.822 | 0.388 | 0.517 | 0.777 | 0.02 | 109.1 | 0.0069 |
| ga | 100 | 0.930, 0.011 | 0.927 to 0.933 | 1.000 | 0.998 | 0.913 | 0.745 | 0.539 | 0.974 | 0.00 | 122.1 | 0.0059 |
| pso | 100 | 0.907, 0.021 | 0.901 to 0.912 | 1.000 | 0.979 | 0.881 | 0.682 | 0.535 | 0.832 | 0.00 | 118.0 | 0.0146 |
| gwo | 100 | 0.923, 0.007 | 0.921 to 0.925 | 1.000 | 1.000 | 0.845 | 0.721 | 0.538 | 0.971 | 0.00 | 127.4 | 0.0053 |

Paired comparisons on the same instances (objective difference, first minus second; the second is a baseline or another search algorithm):

| First | Second | Mean difference | 95% CI | Better | Worse | Equal |
| --- | --- | --- | --- | --- | --- | --- |
| ga | greedy | +0.199 | +0.167 to +0.231 | 20 | 0 | 0 |
| ga | greedy_edf | +0.026 | +0.021 to +0.031 | 20 | 0 | 0 |
| ga | gwo | +0.007 | +0.004 to +0.010 | 18 | 2 | 0 |
| ga | pso | +0.023 | +0.017 to +0.030 | 19 | 1 | 0 |
| ga | random | +0.053 | +0.044 to +0.063 | 20 | 0 | 0 |
| gwo | greedy | +0.192 | +0.160 to +0.224 | 20 | 0 | 0 |
| gwo | greedy_edf | +0.018 | +0.014 to +0.022 | 20 | 0 | 0 |
| gwo | pso | +0.016 | +0.009 to +0.023 | 17 | 3 | 0 |
| gwo | random | +0.046 | +0.036 to +0.056 | 20 | 0 | 0 |
| pso | greedy | +0.176 | +0.147 to +0.205 | 20 | 0 | 0 |
| pso | greedy_edf | +0.002 | -0.006 to +0.010 | 10 | 10 | 0 |
| pso | random | +0.030 | +0.021 to +0.038 | 20 | 0 | 0 |
| random | greedy | +0.146 | +0.119 to +0.173 | 20 | 0 | 0 |
| random | greedy_edf | -0.028 | -0.039 to -0.016 | 2 | 18 | 0 |

Convergence (mean best objective at 5%, 25%, 50%, 100% of the budget):

- random: 0.840, 0.862, 0.868, 0.877
- ga: 0.881, 0.918, 0.926, 0.930
- pso: 0.861, 0.896, 0.903, 0.907
- gwo: 0.889, 0.912, 0.919, 0.923

#### overloaded workload

| Algorithm | Feasible % | Objective (mean, SD) | 95% CI | Coverage | Deadline | Balance | Switching | Preference | Revision | Unscheduled tasks | Runtime ms | Stability SD |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| greedy | 100 | 0.536, 0.084 | 0.497 to 0.576 | 0.725 | 0.494 | 0.875 | 0.268 | 0.372 | 0.120 | 10.40 | 0.1 | 0.0000 |
| greedy_edf | 100 | 0.764, 0.052 | 0.740 to 0.788 | 0.648 | 0.950 | 0.877 | 0.479 | 0.447 | 0.057 | 11.80 | 0.1 | 0.0000 |
| random | 100 | 0.624, 0.051 | 0.611 to 0.637 | 0.619 | 0.669 | 0.875 | 0.322 | 0.440 | 0.363 | 14.27 | 168.4 | 0.0119 |
| ga | 100 | 0.776, 0.044 | 0.764 to 0.787 | 0.633 | 0.898 | 0.880 | 0.655 | 0.444 | 0.701 | 11.68 | 211.5 | 0.0128 |
| pso | 100 | 0.720, 0.052 | 0.706 to 0.733 | 0.625 | 0.813 | 0.880 | 0.545 | 0.441 | 0.578 | 13.07 | 199.6 | 0.0250 |
| gwo | 100 | 0.775, 0.045 | 0.764 to 0.787 | 0.636 | 0.887 | 0.882 | 0.645 | 0.443 | 0.805 | 11.57 | 164.4 | 0.0151 |

Paired comparisons on the same instances (objective difference, first minus second; the second is a baseline or another search algorithm):

| First | Second | Mean difference | 95% CI | Better | Worse | Equal |
| --- | --- | --- | --- | --- | --- | --- |
| ga | greedy | +0.239 | +0.209 to +0.270 | 20 | 0 | 0 |
| ga | greedy_edf | +0.012 | +0.000 to +0.023 | 12 | 8 | 0 |
| ga | gwo | +0.000 | -0.004 to +0.005 | 10 | 10 | 0 |
| ga | pso | +0.056 | +0.048 to +0.063 | 20 | 0 | 0 |
| ga | random | +0.152 | +0.141 to +0.162 | 20 | 0 | 0 |
| gwo | greedy | +0.239 | +0.209 to +0.269 | 20 | 0 | 0 |
| gwo | greedy_edf | +0.011 | -0.002 to +0.025 | 11 | 9 | 0 |
| gwo | pso | +0.056 | +0.049 to +0.062 | 20 | 0 | 0 |
| gwo | random | +0.152 | +0.143 to +0.160 | 20 | 0 | 0 |
| pso | greedy | +0.184 | +0.154 to +0.213 | 20 | 0 | 0 |
| pso | greedy_edf | -0.044 | -0.058 to -0.030 | 1 | 19 | 0 |
| pso | random | +0.096 | +0.089 to +0.103 | 20 | 0 | 0 |
| random | greedy | +0.088 | +0.058 to +0.117 | 18 | 2 | 0 |
| random | greedy_edf | -0.140 | -0.158 to -0.122 | 0 | 20 | 0 |

Convergence (mean best objective at 5%, 25%, 50%, 100% of the budget):

- random: 0.586, 0.604, 0.615, 0.624
- ga: 0.624, 0.738, 0.764, 0.776
- pso: 0.623, 0.679, 0.703, 0.720
- gwo: 0.646, 0.734, 0.762, 0.775


## Full output: equal weights (medium and overloaded)



Generated problems (synthetic weeks, see `generate.go`), not real students. Instances 1..20 per workload, 3 repeats per instance with different algorithm seeds, 4000 objective evaluations per run, Go go1.27.1.

Objective weights (equal): {Coverage:1 Deadline:1 Balance:1 Switching:1 Preference:1 Revision:1}. Mean, SD and 95% t-interval over runs. Feasible % is the share of runs whose schedule passed the independent hard-constraint validator.

#### medium workload

| Algorithm | Feasible % | Objective (mean, SD) | 95% CI | Coverage | Deadline | Balance | Switching | Preference | Revision | Unscheduled tasks | Runtime ms | Stability SD |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| greedy | 100 | 0.631, 0.058 | 0.604 to 0.658 | 1.000 | 0.724 | 0.899 | 0.293 | 0.414 | 0.457 | 0.00 | 0.1 | 0.0000 |
| greedy_edf | 100 | 0.797, 0.022 | 0.787 to 0.808 | 1.000 | 1.000 | 0.777 | 0.485 | 0.530 | 0.991 | 0.00 | 0.1 | 0.0000 |
| random | 100 | 0.769, 0.030 | 0.762 to 0.777 | 0.999 | 0.876 | 0.839 | 0.445 | 0.515 | 0.943 | 0.03 | 105.4 | 0.0107 |
| ga | 100 | 0.862, 0.021 | 0.856 to 0.867 | 1.000 | 0.970 | 0.890 | 0.785 | 0.536 | 0.990 | 0.02 | 122.1 | 0.0111 |
| pso | 100 | 0.826, 0.032 | 0.818 to 0.835 | 1.000 | 0.906 | 0.868 | 0.710 | 0.531 | 0.942 | 0.00 | 117.4 | 0.0162 |
| gwo | 100 | 0.848, 0.019 | 0.843 to 0.853 | 1.000 | 0.991 | 0.820 | 0.757 | 0.532 | 0.989 | 0.00 | 129.3 | 0.0125 |

Paired comparisons on the same instances (objective difference, first minus second; the second is a baseline or another search algorithm):

| First | Second | Mean difference | 95% CI | Better | Worse | Equal |
| --- | --- | --- | --- | --- | --- | --- |
| ga | greedy | +0.231 | +0.202 to +0.259 | 20 | 0 | 0 |
| ga | greedy_edf | +0.065 | +0.054 to +0.075 | 20 | 0 | 0 |
| ga | gwo | +0.014 | +0.005 to +0.022 | 15 | 5 | 0 |
| ga | pso | +0.036 | +0.027 to +0.044 | 20 | 0 | 0 |
| ga | random | +0.092 | +0.084 to +0.101 | 20 | 0 | 0 |
| gwo | greedy | +0.217 | +0.191 to +0.244 | 20 | 0 | 0 |
| gwo | greedy_edf | +0.051 | +0.041 to +0.060 | 19 | 1 | 0 |
| gwo | pso | +0.022 | +0.013 to +0.031 | 18 | 2 | 0 |
| gwo | random | +0.079 | +0.069 to +0.088 | 20 | 0 | 0 |
| pso | greedy | +0.195 | +0.167 to +0.223 | 20 | 0 | 0 |
| pso | greedy_edf | +0.029 | +0.017 to +0.041 | 18 | 2 | 0 |
| pso | random | +0.057 | +0.052 to +0.062 | 20 | 0 | 0 |
| random | greedy | +0.138 | +0.113 to +0.164 | 20 | 0 | 0 |
| random | greedy_edf | -0.028 | -0.040 to -0.015 | 4 | 16 | 0 |

Convergence (mean best objective at 5%, 25%, 50%, 100% of the budget):

- random: 0.734, 0.756, 0.762, 0.769
- ga: 0.768, 0.835, 0.853, 0.862
- pso: 0.758, 0.803, 0.819, 0.826
- gwo: 0.775, 0.813, 0.834, 0.848

#### overloaded workload

| Algorithm | Feasible % | Objective (mean, SD) | 95% CI | Coverage | Deadline | Balance | Switching | Preference | Revision | Unscheduled tasks | Runtime ms | Stability SD |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| greedy | 100 | 0.476, 0.052 | 0.452 to 0.500 | 0.725 | 0.494 | 0.875 | 0.268 | 0.372 | 0.120 | 10.40 | 0.1 | 0.0000 |
| greedy_edf | 100 | 0.576, 0.044 | 0.556 to 0.597 | 0.648 | 0.950 | 0.877 | 0.479 | 0.447 | 0.057 | 11.80 | 0.1 | 0.0000 |
| random | 100 | 0.600, 0.038 | 0.590 to 0.610 | 0.603 | 0.497 | 0.878 | 0.390 | 0.442 | 0.793 | 13.62 | 175.0 | 0.0077 |
| ga | 100 | 0.725, 0.036 | 0.716 to 0.734 | 0.618 | 0.695 | 0.880 | 0.743 | 0.448 | 0.966 | 12.43 | 194.7 | 0.0144 |
| pso | 100 | 0.682, 0.034 | 0.673 to 0.691 | 0.616 | 0.611 | 0.879 | 0.646 | 0.442 | 0.896 | 13.25 | 189.2 | 0.0137 |
| gwo | 100 | 0.719, 0.030 | 0.711 to 0.727 | 0.623 | 0.682 | 0.879 | 0.698 | 0.445 | 0.988 | 12.27 | 208.3 | 0.0142 |

Paired comparisons on the same instances (objective difference, first minus second; the second is a baseline or another search algorithm):

| First | Second | Mean difference | 95% CI | Better | Worse | Equal |
| --- | --- | --- | --- | --- | --- | --- |
| ga | greedy | +0.249 | +0.232 to +0.266 | 20 | 0 | 0 |
| ga | greedy_edf | +0.149 | +0.135 to +0.162 | 20 | 0 | 0 |
| ga | gwo | +0.006 | -0.002 to +0.013 | 13 | 7 | 0 |
| ga | pso | +0.043 | +0.034 to +0.052 | 20 | 0 | 0 |
| ga | random | +0.125 | +0.114 to +0.135 | 20 | 0 | 0 |
| gwo | greedy | +0.243 | +0.226 to +0.261 | 20 | 0 | 0 |
| gwo | greedy_edf | +0.143 | +0.129 to +0.157 | 20 | 0 | 0 |
| gwo | pso | +0.037 | +0.029 to +0.046 | 20 | 0 | 0 |
| gwo | random | +0.119 | +0.108 to +0.130 | 20 | 0 | 0 |
| pso | greedy | +0.206 | +0.186 to +0.226 | 20 | 0 | 0 |
| pso | greedy_edf | +0.106 | +0.088 to +0.123 | 20 | 0 | 0 |
| pso | random | +0.081 | +0.073 to +0.090 | 20 | 0 | 0 |
| random | greedy | +0.125 | +0.106 to +0.143 | 20 | 0 | 0 |
| random | greedy_edf | +0.024 | +0.007 to +0.041 | 15 | 5 | 0 |

Convergence (mean best objective at 5%, 25%, 50%, 100% of the budget):

- random: 0.564, 0.586, 0.595, 0.600
- ga: 0.596, 0.674, 0.710, 0.725
- pso: 0.596, 0.643, 0.665, 0.682
- gwo: 0.602, 0.661, 0.691, 0.719

