#!/usr/bin/env python3

import json
import os
import sys
from datetime import datetime
from pathlib import Path

def load_json_results(file_path):
    """Load JSON results from a file."""
    try:
        with open(file_path, 'r') as f:
            return json.load(f)
    except (FileNotFoundError, json.JSONDecodeError) as e:
        print(f"Warning: Could not load {file_path}: {e}")
        return None

def calculate_metrics(data):
    """Calculate key metrics from test data."""
    if not data or 'metrics' not in data:
        return {}
    
    metrics = data['metrics']
    calculated = {}
    
    # HTTP request metrics
    if 'http_req_duration' in metrics:
        duration = metrics['http_req_duration']
        calculated['avg_latency_ms'] = duration.get('avg', 0) * 1000
        calculated['p95_latency_ms'] = duration.get('p(95)', 0) * 1000
        calculated['p99_latency_ms'] = duration.get('p(99)', 0) * 1000
        calculated['max_latency_ms'] = duration.get('max', 0) * 1000
    
    # Request rate
    if 'http_reqs' in metrics:
        http_reqs = metrics['http_reqs']
        calculated['total_requests'] = http_reqs.get('count', 0)
        calculated['requests_per_second'] = http_reqs.get('rate', 0)
    
    # Error rate
    if 'http_req_failed' in metrics:
        failed = metrics['http_req_failed']
        calculated['error_rate_percent'] = failed.get('rate', 0) * 100
    
    # Custom metrics
    if 'errors' in metrics:
        errors = metrics['errors']
        calculated['error_rate_percent'] = errors.get('rate', 0) * 100
    
    if 'response_time' in metrics:
        response_time = metrics['response_time']
        calculated['avg_response_time_ms'] = response_time.get('avg', 0) * 1000
    
    return calculated

def assess_performance(metrics):
    """Assess performance based on metrics."""
    assessment = {
        'latency': 'UNKNOWN',
        'throughput': 'UNKNOWN',
        'error_rate': 'UNKNOWN',
        'overall': 'UNKNOWN'
    }
    
    # Latency assessment
    p95_latency = metrics.get('p95_latency_ms', 0)
    if p95_latency < 50:
        assessment['latency'] = 'EXCELLENT'
    elif p95_latency < 100:
        assessment['latency'] = 'GOOD'
    elif p95_latency < 200:
        assessment['latency'] = 'ACCEPTABLE'
    else:
        assessment['latency'] = 'POOR'
    
    # Throughput assessment
    rps = metrics.get('requests_per_second', 0)
    if rps > 1000:
        assessment['throughput'] = 'EXCELLENT'
    elif rps > 500:
        assessment['throughput'] = 'GOOD'
    elif rps > 100:
        assessment['throughput'] = 'ACCEPTABLE'
    else:
        assessment['throughput'] = 'POOR'
    
    # Error rate assessment
    error_rate = metrics.get('error_rate_percent', 0)
    if error_rate < 1:
        assessment['error_rate'] = 'EXCELLENT'
    elif error_rate < 5:
        assessment['error_rate'] = 'GOOD'
    elif error_rate < 10:
        assessment['error_rate'] = 'ACCEPTABLE'
    else:
        assessment['error_rate'] = 'POOR'
    
    # Overall assessment
    scores = []
    for key, value in assessment.items():
        if key != 'overall':
            if value == 'EXCELLENT':
                scores.append(4)
            elif value == 'GOOD':
                scores.append(3)
            elif value == 'ACCEPTABLE':
                scores.append(2)
            else:
                scores.append(1)
    
    if scores:
        avg_score = sum(scores) / len(scores)
        if avg_score >= 3.5:
            assessment['overall'] = 'EXCELLENT'
        elif avg_score >= 2.5:
            assessment['overall'] = 'GOOD'
        elif avg_score >= 1.5:
            assessment['overall'] = 'ACCEPTABLE'
        else:
            assessment['overall'] = 'POOR'
    
    return assessment

def generate_report():
    """Generate comprehensive load test report."""
    results_dir = Path('/results')
    
    # Find all result files
    test_files = {
        'basic': results_dir / 'basic-test-results.json',
        'stress': results_dir / 'stress-test-results.json',
        'spike': results_dir / 'spike-test-results.json',
        'volume': results_dir / 'volume-test-results.json',
        'endurance': results_dir / 'endurance-test-results.json',
        'k6': results_dir / 'k6-summary.json',
        'go': results_dir / 'go-load-test-results.json',
        'ab': results_dir / 'ab-results.txt',
    }
    
    report = {
        'timestamp': datetime.now().isoformat(),
        'test_summary': {},
        'scenario_results': {},
        'recommendations': [],
        'production_readiness': 'UNKNOWN'
    }
    
    # Process each test scenario
    for scenario, file_path in test_files.items():
        if scenario in ['k6', 'go', 'ab']:
            continue  # Skip non-scenario files for now
        
        print(f"Processing {scenario} test results...")
        
        data = load_json_results(file_path)
        if data:
            metrics = calculate_metrics(data)
            assessment = assess_performance(metrics)
            
            report['scenario_results'][scenario] = {
                'metrics': metrics,
                'assessment': assessment,
                'raw_data': data
            }
    
    # Generate recommendations
    recommendations = []
    
    # Analyze results across scenarios
    if 'stress' in report['scenario_results']:
        stress_assessment = report['scenario_results']['stress']['assessment']
        if stress_assessment['overall'] in ['POOR', 'ACCEPTABLE']:
            recommendations.append({
                'category': 'Performance',
                'issue': 'Stress test performance is below optimal',
                'recommendation': 'Consider increasing Redis memory, optimizing Lua scripts, or scaling horizontally'
            })
    
    if 'spike' in report['scenario_results']:
        spike_assessment = report['scenario_results']['spike']['assessment']
        if spike_assessment['overall'] in ['POOR', 'ACCEPTABLE']:
            recommendations.append({
                'category': 'Scalability',
                'issue': 'System struggles with sudden load spikes',
                'recommendation': 'Implement auto-scaling, increase circuit breaker thresholds, or add load shedding'
            })
    
    if 'endurance' in report['scenario_results']:
        endurance_assessment = report['scenario_results']['endurance']['assessment']
        if endurance_assessment['overall'] in ['POOR', 'ACCEPTABLE']:
            recommendations.append({
                'category': 'Reliability',
                'issue': 'System performance degrades over time',
                'recommendation': 'Check for memory leaks, optimize garbage collection, or implement cache warming'
            })
    
    # Overall production readiness assessment
    all_assessments = [result['assessment']['overall'] for result in report['scenario_results'].values()]
    if all_assessments:
        excellent_count = all_assessments.count('EXCELLENT')
        good_count = all_assessments.count('GOOD')
        acceptable_count = all_assessments.count('ACCEPTABLE')
        poor_count = all_assessments.count('POOR')
        
        if poor_count > 0:
            report['production_readiness'] = 'NOT_READY'
            recommendations.append({
                'category': 'Production Readiness',
                'issue': 'Some tests show poor performance',
                'recommendation': 'Address performance issues before production deployment'
            })
        elif acceptable_count > excellent_count + good_count:
            report['production_readiness'] = 'CONDITIONAL'
            recommendations.append({
                'category': 'Production Readiness',
                'issue': 'Performance is acceptable but not optimal',
                'recommendation': 'Consider optimization or deploy with monitoring and alerting'
            })
        else:
            report['production_readiness'] = 'READY'
            recommendations.append({
                'category': 'Production Readiness',
                'issue': 'Performance meets production standards',
                'recommendation': 'System is ready for production deployment'
            })
    
    report['recommendations'] = recommendations
    
    # Save comprehensive report
    report_file = results_dir / 'comprehensive-load-test-report.json'
    with open(report_file, 'w') as f:
        json.dump(report, f, indent=2)
    
    # Generate human-readable summary
    summary_file = results_dir / 'load-test-summary.txt'
    with open(summary_file, 'w') as f:
        f.write("LOAD TEST SUMMARY REPORT\n")
        f.write("=" * 50 + "\n\n")
        f.write(f"Generated: {datetime.now().strftime('%Y-%m-%d %H:%M:%S')}\n\n")
        
        f.write("PRODUCTION READINESS: ")
        readiness = report['production_readiness']
        if readiness == 'READY':
            f.write("✅ READY\n")
        elif readiness == 'CONDITIONAL':
            f.write("⚠️  CONDITIONAL\n")
        else:
            f.write("❌ NOT READY\n")
        f.write("\n")
        
        f.write("SCENARIO RESULTS:\n")
        f.write("-" * 20 + "\n")
        for scenario, result in report['scenario_results'].items():
            f.write(f"\n{scenario.upper()} TEST:\n")
            assessment = result['assessment']
            f.write(f"  Overall: {assessment['overall']}\n")
            f.write(f"  Latency: {assessment['latency']}\n")
            f.write(f"  Throughput: {assessment['throughput']}\n")
            f.write(f"  Error Rate: {assessment['error_rate']}\n")
            
            metrics = result['metrics']
            if metrics:
                f.write(f"  Avg Latency: {metrics.get('avg_latency_ms', 0):.2f}ms\n")
                f.write(f"  P95 Latency: {metrics.get('p95_latency_ms', 0):.2f}ms\n")
                f.write(f"  RPS: {metrics.get('requests_per_second', 0):.2f}\n")
                f.write(f"  Error Rate: {metrics.get('error_rate_percent', 0):.2f}%\n")
        
        f.write("\nRECOMMENDATIONS:\n")
        f.write("-" * 15 + "\n")
        for rec in recommendations:
            f.write(f"\n{rec['category']}: {rec['issue']}\n")
            f.write(f"  → {rec['recommendation']}\n")
    
    print(f"✅ Comprehensive report generated: {report_file}")
    print(f"✅ Summary report generated: {summary_file}")
    
    # Print summary to console
    print("\n" + "="*50)
    print("LOAD TEST SUMMARY")
    print("="*50)
    print(f"Production Readiness: {readiness}")
    print(f"Total Scenarios Tested: {len(report['scenario_results'])}")
    print(f"Recommendations: {len(recommendations)}")
    print("="*50)

if __name__ == '__main__':
    generate_report()
