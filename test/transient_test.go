// Copyright 2026 Proofpoint, Inc.
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//     http://www.apache.org/licenses/LICENSE-2.0
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package test

import (
	"errors"
	"testing"

	// nolint:revive // Allow dot imports for readability in tests
	. "github.com/smartystreets/goconvey/convey"
	"go.acuvity.ai/elemental"
	"go.acuvity.ai/elemental/test/transientmodel"
)

type recorder struct {
	count int
}

func (r *recorder) RecordTransientValidation() {
	if r == nil {
		return
	}
	r.count++
}

func attributes(err error) []string {

	var errs elemental.Errors
	if !errors.As(err, &errs) {
		return nil
	}

	out := make([]string, 0, len(errs))
	for _, e := range errs {
		switch data := e.Data.(type) {
		case map[string]any:
			out = append(out, data["attribute"].(string))
		case map[string]string:
			out = append(out, data["attribute"])
		}
	}

	return out
}

func validSource() *transientmodel.Source {

	s := transientmodel.NewSource()
	s.Name = "name"
	s.Password = "secret"
	s.Pin = "1234"
	s.Retries = 2
	s.Credentials = &transientmodel.Credentials{Token: "token"}
	s.Headers = []*transientmodel.Header{{Name: "Authorization", Value: "Bearer x"}}

	return s
}

func TestTransientValidatorImplementations(t *testing.T) {

	Convey("Given the generated models", t, func() {

		Convey("Then the models holding transient constraints implement TransientValidator", func() {
			for _, obj := range []any{
				transientmodel.NewSource(),      // direct constraints
				transientmodel.NewCredentials(), // detached, direct constraints
				transientmodel.NewHeader(),      // detached, direct constraints
				transientmodel.NewHolder(),      // only through a refList of another identity
				transientmodel.NewLoop(),        // only through a refMap of recursive detached nodes
				transientmodel.NewNode(),        // recursive, direct constraints
			} {
				_, ok := obj.(elemental.TransientValidator)
				So(ok, ShouldBeTrue)
			}
		})

		Convey("Then the models without transient constraints do not implement it", func() {
			for _, obj := range []any{
				transientmodel.NewPlain(),  // transient attribute without constraints
				transientmodel.NewOpaque(), // constraints only behind a transient ref
				transientmodel.NewRoot(),
			} {
				_, ok := obj.(elemental.TransientValidator)
				So(ok, ShouldBeFalse)
			}
		})
	})
}

func TestValidateSkipsTransient(t *testing.T) {

	Convey("Given a source missing every transient value", t, func() {

		s := transientmodel.NewSource()
		s.Name = "name"
		s.Credentials = &transientmodel.Credentials{}
		s.Headers = []*transientmodel.Header{{Name: "Authorization"}}

		Convey("Then Validate should not complain", func() {
			So(s.Validate(), ShouldBeNil)
		})

		Convey("Then ValidateTransient should require them, the ones of the object first", func() {
			So(attributes(s.ValidateTransient(nil)), ShouldResemble, []string{"password", "pin"})

			s.Password = "secret"
			s.Pin = "1234"
			So(attributes(s.ValidateTransient(nil)), ShouldResemble, []string{
				"credentials/token",
				"headers/0/value",
				"retries", // zero, and min_value applies when not only validating the given values
			})
		})

		Convey("Then ValidateTransientValues should not complain", func() {
			So(s.ValidateTransientValues(), ShouldBeNil)
		})
	})
}

func TestValidateTransient(t *testing.T) {

	Convey("Given a valid source", t, func() {

		s := validSource()

		Convey("Then ValidateTransient should pass", func() {
			So(s.ValidateTransient(nil), ShouldBeNil)
		})

		Convey("Then ValidateTransientValues should pass", func() {
			So(s.ValidateTransientValues(), ShouldBeNil)
		})
	})

	Convey("Given a source with invalid transient values", t, func() {

		s := validSource()
		s.Password = "a3c"                // $nothree
		s.Pin = "12a"                     // allowed_chars
		s.Credentials.Token = "123456789" // max_length 8, nested ref
		s.Headers[0].Value = ""           // required, nested refList

		Convey("Then ValidateTransient should report the nested errors with the value errors, like Validate does", func() {
			So(attributes(s.ValidateTransient(nil)), ShouldResemble, []string{
				"credentials/token",
				"headers/0/value",
				"password",
				"pin",
			})
		})

		Convey("Then a required error of the object itself should hide its value errors, like Validate does", func() {
			s.Pin = ""
			So(attributes(s.ValidateTransient(nil)), ShouldResemble, []string{"pin"})
		})

		Convey("Then ValidateTransientValues should report the value errors", func() {
			So(attributes(s.ValidateTransientValues()), ShouldResemble, []string{
				"credentials/token",
				"password",
				"pin",
			})
		})
	})

	Convey("Given a source with a too short password", t, func() {

		s := validSource()
		s.Password = "ab"

		Convey("Then both passes should report it", func() {
			So(attributes(s.ValidateTransient(nil)), ShouldResemble, []string{"password"})
			So(attributes(s.ValidateTransientValues()), ShouldResemble, []string{"password"})
		})
	})

	Convey("Given a source with zero retries", t, func() {

		s := validSource()
		s.Retries = 0

		Convey("Then ValidateTransient should apply min_value", func() {
			So(attributes(s.ValidateTransient(nil)), ShouldResemble, []string{"retries"})
		})

		Convey("Then ValidateTransientValues should ignore the zero value", func() {
			So(s.ValidateTransientValues(), ShouldBeNil)
		})
	})

	Convey("Given a source with a transient enum outside of its choices", t, func() {

		s := validSource()
		s.Mode = "Medium"

		Convey("Then the choices of a transient enum should not be validated", func() {
			So(s.ValidateTransient(nil), ShouldBeNil)
		})
	})
}

func TestValidateTransientDefaultValues(t *testing.T) {

	Convey("Given a source with a zero transient attribute that has a default value", t, func() {

		s := validSource()
		s.Region = ""

		Convey("Then ValidateTransient should validate the default value, like Validate does", func() {
			So(s.ValidateTransient(nil), ShouldBeNil)
			So(s.Region, ShouldEqual, "us")
		})

		Convey("Then ValidateTransientValues should validate the default value too", func() {
			So(s.ValidateTransientValues(), ShouldBeNil)
			So(s.Region, ShouldEqual, "us")
		})
	})

	Convey("Given a source with an invalid transient attribute that has a default value", t, func() {

		s := validSource()
		s.Region = "x"

		Convey("Then both passes should report it", func() {
			So(attributes(s.ValidateTransient(nil)), ShouldResemble, []string{"region"})
			So(attributes(s.ValidateTransientValues()), ShouldResemble, []string{"region"})
		})
	})
}

func TestValidateTransientRecorder(t *testing.T) {

	Convey("Given a recorder", t, func() {

		r := &recorder{}

		Convey("When the validation passes, it should be recorded", func() {
			So(validSource().ValidateTransient(r), ShouldBeNil)
			So(r.count, ShouldEqual, 1)
		})

		Convey("When the validation fails, it should be recorded too", func() {
			So(transientmodel.NewSource().ValidateTransient(r), ShouldNotBeNil)
			So(r.count, ShouldEqual, 1)
		})

		Convey("When the values are validated, nothing should be recorded", func() {
			So(validSource().ValidateTransientValues(), ShouldBeNil)
			So(r.count, ShouldEqual, 0)
		})

		Convey("When the nested objects are validated, only the call itself should be recorded", func() {
			h := transientmodel.NewHolder()
			h.Sources = transientmodel.SourcesList{validSource(), validSource()}
			So(h.ValidateTransient(r), ShouldBeNil)
			So(r.count, ShouldEqual, 1)
		})
	})

	Convey("Given a nil recorder pointer", t, func() {

		var r *recorder

		Convey("Then the validation should not panic", func() {
			So(func() { _ = validSource().ValidateTransient(r) }, ShouldNotPanic)
		})
	})
}

func TestValidateTransientNested(t *testing.T) {

	Convey("Given a holder of other identities", t, func() {

		invalid := validSource()
		invalid.Pin = ""

		h := transientmodel.NewHolder()
		h.Sources = transientmodel.SourcesList{validSource(), nil, invalid}

		Convey("Then the nested identities should be validated, skipping nil items", func() {
			So(attributes(h.ValidateTransient(nil)), ShouldResemble, []string{"sources/2/pin"})
		})
	})

	Convey("Given recursive nodes in a loop", t, func() {

		l := transientmodel.NewLoop()
		l.Next = transientmodel.NewLoop()
		l.Next.Nodes = map[string]*transientmodel.Node{
			"a": {Secret: "s", Child: &transientmodel.Node{Child: &transientmodel.Node{Secret: "s"}}},
		}

		Convey("Then the deepest missing secret should be reported", func() {
			So(attributes(l.ValidateTransient(nil)), ShouldResemble, []string{"next/nodes/a/child/secret"})
		})

		Convey("Then ValidateTransientValues should not complain", func() {
			So(l.ValidateTransientValues(), ShouldBeNil)
		})
	})

	Convey("Given an opaque object holding credentials through a transient ref", t, func() {

		o := transientmodel.NewOpaque()
		o.Draft = &transientmodel.Credentials{}

		Convey("Then Validate should not follow the transient ref", func() {
			So(o.Validate(), ShouldBeNil)
		})
	})
}
