import pytest

from model_registry.types.artifacts import Metric, Parameter
from mr_openapi import Metric as MetricBaseModel
from mr_openapi import Parameter as ParameterBaseModel
from mr_openapi import ParameterType


@pytest.mark.parametrize(
    ("value", "parameter_type"),
    [
        ("adam", ParameterType.STRING),
        (0.5, ParameterType.NUMBER),
        (True, ParameterType.BOOLEAN),
        (False, ParameterType.BOOLEAN),
        ({"lr": 0.1, "layers": [64, 32]}, ParameterType.OBJECT),
    ],
)
def test_parameter_value_round_trip(value, parameter_type):
    """A Parameter read back from what the client sends keeps its value."""
    param = Parameter(name="p", value=value, parameter_type=parameter_type)

    for sent in (param.create().value, param.update().value, param.as_basemodel().value):
        read_back = Parameter.from_basemodel(ParameterBaseModel(name="p", value=sent, parameterType=parameter_type))
        assert read_back.value == value


@pytest.mark.parametrize(
    ("stored", "expected"),
    [("true", True), ("True", True), ("false", False), ("False", False)],
)
def test_parameter_boolean_from_server(stored, expected):
    """Boolean values stored by other clients, or by older versions of this one, are parsed correctly."""
    param = Parameter.from_basemodel(ParameterBaseModel(name="p", value=stored, parameterType=ParameterType.BOOLEAN))
    assert param.value is expected


def test_metric_step_round_trip():
    """A Metric with a step can be sent, and read back from the server's JSON (where step is an integer)."""
    metric = Metric(name="loss", value=0.25, step=3)
    for sent in (metric.create(), metric.update(), metric.as_basemodel()):
        assert sent.step == 3

    from_server = MetricBaseModel.from_dict({"name": "loss", "value": 0.25, "step": 3})
    assert from_server is not None
    assert Metric.from_basemodel(from_server).step == 3


def test_metric_without_step_from_server():
    """The server omits step when a metric was logged without one."""
    from_server = MetricBaseModel.from_dict({"name": "loss", "value": 0.25})
    assert from_server is not None
    assert Metric.from_basemodel(from_server).step == 0


@pytest.mark.parametrize("seed", [9223372036854775807, -9007199254740993])
def test_parameter_integer_seed_round_trip(seed):
    param = Parameter(name="seed", value=seed, parameter_type=ParameterType.NUMBER)
    for sent in (param.create(), param.update(), param.as_basemodel()):
        assert sent.value == str(seed)
        stored = ParameterBaseModel(name="seed", value=sent.value, parameterType=ParameterType.NUMBER)
        assert Parameter.from_basemodel(stored).value == seed


def test_parameter_number_with_exponent():
    stored = ParameterBaseModel(name="lr", value="1e-4", parameterType=ParameterType.NUMBER)
    assert Parameter.from_basemodel(stored).value == 0.0001
