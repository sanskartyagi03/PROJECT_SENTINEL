import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  vus: 500,
  duration: '30s',
  thresholds: {
    http_req_duration: ['p(95)<300'],
    http_req_failed: ['rate<0.05'],
    http_reqs: ['rate>100'],
  },
};

export default function () {
  const res = http.get('http://localhost:8080/data');

  check(res, {
    'status is 200': (r) => r.status === 200,
  });

  sleep(0.1);
}
